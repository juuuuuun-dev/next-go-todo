# このリポジトリ固有のレビュー観点

Next.js 16.5（`experimental.goRoutes`、Turbopack、`cacheComponents`）+ Go の todo アプリ。
Next.js は学習データの知識と異なる部分がある。規約に自信がない場合は
`node_modules/next/dist/docs/` の該当ドキュメントを読んで裏を取る
（Go ルートは `app/api-reference/file-conventions/route-go.md`）。

## 構成

```
app/api/**/route.go        Go Route Handler（package route）
app/api/**/route_test.go   httptest によるハンドラーのテスト
internal/todo/store.go     JSON ファイル永続化（List/Create/Update/Delete）
internal/todo/http.go      WriteJSON / WriteError / DecodeJSON
app/todo-app.tsx           クライアント（"use client"）。api<T>() で /api/todos を呼ぶ
```

## Go Route Handler（route.go）の規約

違反すると、ビルドエラーになるか、実行時に黙って動かない。

- `package route` にする。`package main` は不可。同じディレクトリの `.go` ファイルはすべて同じパッケージ名にする。
- HTTP メソッド関数（`GET` `POST` `PUT` `PATCH` `DELETE` `HEAD` `OPTIONS`）は **`route.go` に**定義する。兄弟ファイルにだけ定義した関数はハンドラーとして登録されない。
- シグネチャは `func X(w http.ResponseWriter, r *http.Request)`。戻り値なし。
- 動的セグメントは `r.PathValue("id")` で読む。catch-all で区切りを区別したいときは `ParamValues(r, name)` を使う。ただし `go test` では生成されないので、テストからは使えない。
- `zz_next_route_*.go` は生成コード用に予約されている。作らない。
- `MaxDuration` は整数リテラルの `const` / `var` にする。`time.Duration` 型にしたり、式で書いたりするとビルドエラーになる。
- ヘッダーは `WriteHeader` や `Write` より**前**に設定する。後から設定すると無視される。
- 本番では全 Go ルートが 1 プロセスで動く。`http.DefaultServeMux` への登録、`flag` 定義、グローバルな登録処理、`init` での副作用は、ルート間で衝突したり共有されたりする。
- 開発時はルートごとに別プロセスで動く。**パッケージ変数のメモリ上の状態はルート間で共有されない**（`/api/todos` と `/api/todos/[id]` は別プロセス）。状態はファイルなどの外部に持つ必要がある。
- ハンドラー内で panic すると接続が切れ、エラーレスポンスも返らない。panic しうる操作（nil 参照、範囲外アクセス）に注意する。
- 実行時のファイル読み込みはビルドでトレースされない。同梱したいアセットは `go:embed` を使う。
- 環境変数はプロセス環境から読む。`next.config` の env インライン化は効かない。
- CGO 無効でビルドされる。CGO 必須の依存は使えない。
- WebSocket と HTTP trailers は使えない。
- Go ハンドラーと同じ URL に page や別の Route Handler は置けない。

## internal/todo の設計方針

- **全操作は `mu` を取って load → 変更 → save する**。ロックを取らずに load/save する関数を追加したり、load と save の間でロックを外したりすると、更新が失われる。
  - 注意：`mu` は同一プロセス内でしか効かない。開発時はルートごとに別プロセスなので、プロセスをまたぐ同時更新は防げない（既存の制約）。これを悪化させる変更（例：ロック区間外での読み書き）は指摘する。
- `save` は一時ファイル → `os.Rename` でアトミックに書く。直接 `os.WriteFile` で上書きする変更は、書き込み途中のクラッシュでデータが壊れるので指摘する。
- データファイルのパスは `TODO_DATA_FILE`（テストでは `t.TempDir()`）。ハードコードしたパスや、ユーザー入力からパスを組み立てる処理は指摘する。
- バリデーションは `normalizeTitle` に集約されている（前後の空白を除去し、1〜200 文字。**rune 数**で数える）。`len(title)` でバイト数を数えると日本語で誤判定するので指摘する。
- エラーはセンチネル（`ErrNotFound`、`ErrInvalidTitle`）で返し、`WriteError` が `errors.Is` で HTTP ステータスに変換する。新しいエラーを足したら `WriteError` にも分岐が必要。足さないと 500 と「internal error」になる。
- 想定外のエラーは `WriteError` でログに出し、クライアントには `"internal error"` だけ返す。`err.Error()` をそのままレスポンスに出す変更は、内部情報（ファイルパスなど）が漏れるので指摘する。
- リクエストボディは必ず `DecodeJSON` を通す（`MaxBytesReader` で 64KiB に制限）。`json.NewDecoder(r.Body)` を直接使う新しいハンドラーは、サイズ制限が抜けるので指摘する。
- 部分更新は `Patch` のポインタフィールドで「未指定」と「ゼロ値」を区別する。`Done bool` のように非ポインタにすると、未指定が `false` として扱われる。

## API 契約（Go ⇔ フロント）

- レスポンスの JSON の形は `internal/todo/store.go` の `Todo` 構造体（JSON タグ、camelCase）が正本。`app/todo-app.tsx` の `type Todo` と突き合わせて一致しているか確認し、片方だけ変わっていたら指摘する。
- エラー時のボディは `{"error": "..."}`。フロントの `api<T>()` は `body.error` を表示する。
- `DELETE` は `204` でボディなし。フロントは `res.status === 204` のときパースしない。204 以外の成功ステータスでボディを空にすると、フロントの `res.json()` が失敗する。
- `Content-Type: application/json` はテストで検証されている（`decode` ヘルパー）。

## テストの書き方（既存に合わせる）

- `useTempStore(t)` で一時ファイルに切り替える。本物の `data/todos.json` に触るテストは指摘する。
- `do(...)`、`decode[T]`、`assertError` ヘルパーを使い、テーブル駆動またはシナリオ単位で書く。
- 新しいハンドラー、エラー分岐、バリデーションには、正常系とエラー系の両方のテストを期待する。
- `[id]` ルートのテストでは `r.PathValue` が必要なので、`req.SetPathValue("id", ...)` で設定する。

## フロントエンド（Next.js / React）

- `app/todo-app.tsx` は `"use client"`。サーバー専用のもの（`fs`、秘密の環境変数）を import していないか確認する。
- `cacheComponents: true` が有効。サーバーコンポーネントで動的データを扱う変更は、`<Suspense>` やキャッシュの扱いが Next.js 16 の規約に沿っているかを docs で確認する。
- 楽観的更新や `setTodos` の更新では、関数形式（`prev => ...`）で古い state を参照していないかを確認する。
- ユーザー入力を `dangerouslySetInnerHTML` に渡していないかを確認する。
