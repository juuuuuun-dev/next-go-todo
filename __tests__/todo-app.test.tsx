// 実行: npx vitest run __tests__/todo-app.test.tsx
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import TodoApp from "@/app/todo-app";

type Priority = "high" | "medium" | "low";
type Todo = {
  id: string;
  title: string;
  done: boolean;
  priority: Priority;
  createdAt: string;
};

const todo = (over: Partial<Todo> & { id: string; title: string }): Todo => ({
  done: false,
  priority: "medium",
  createdAt: "2026-01-01T00:00:00Z",
  ...over,
});

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

type Handler = (url: string, init?: RequestInit) => Response | Promise<Response>;

let fetchMock: ReturnType<typeof vi.fn>;

function mockFetch(handler: Handler) {
  fetchMock = vi.fn(async (url: string, init?: RequestInit) => handler(url, init));
  vi.stubGlobal("fetch", fetchMock);
}

/** GET 以外の呼び出しだけを [url, method, body] で取り出す */
function writes() {
  return fetchMock.mock.calls
    .filter(([, init]) => (init?.method ?? "GET") !== "GET")
    .map(([url, init]) => ({
      url: url as string,
      method: init.method as string,
      body: init.body ? JSON.parse(init.body as string) : undefined,
    }));
}

async function renderApp(initial: Todo[], handler?: Handler) {
  mockFetch((url, init) => {
    if ((init?.method ?? "GET") === "GET" && url === "/api/todos") return json(initial);
    return handler ? handler(url, init) : json({ error: "unexpected" }, 500);
  });
  render(<TodoApp />);
  await waitFor(() => expect(screen.queryByText("読み込み中…")).toBeNull());
}

beforeEach(() => {
  vi.unstubAllGlobals();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("初期ロード", () => {
  it("読み込み中表示のあと GET /api/todos の結果を表示する", async () => {
    mockFetch(() => json([todo({ id: "1", title: "牛乳を買う", priority: "high" })]));
    render(<TodoApp />);
    expect(screen.getByText("読み込み中…")).toBeTruthy();
    expect(await screen.findByText("牛乳を買う")).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0][0]).toBe("/api/todos");
    expect(fetchMock.mock.calls[0][1]?.method).toBeUndefined();
    const sel = screen.getByLabelText("牛乳を買う の優先度") as HTMLSelectElement;
    expect(sel.value).toBe("high");
  });

  it("Todo が空なら空メッセージを表示する", async () => {
    await renderApp([]);
    expect(screen.getByText("Todo はありません")).toBeTruthy();
    expect(screen.getByText("残り 0 件")).toBeTruthy();
  });

  it("取得失敗時は API のエラーメッセージを表示する", async () => {
    mockFetch(() => json({ error: "internal error" }, 500));
    render(<TodoApp />);
    expect((await screen.findByRole("alert")).textContent).toBe("internal error");
  });

  it("エラーボディが JSON でなければ HTTP ステータスを表示する", async () => {
    mockFetch(() => new Response("oops", { status: 502 }));
    render(<TodoApp />);
    expect((await screen.findByRole("alert")).textContent).toBe("HTTP 502");
  });
});

describe("追加", () => {
  it("タイトルと既定の優先度 medium で POST し、一覧に追加して入力を戻す", async () => {
    const created = todo({ id: "n1", title: "新しいタスク" });
    await renderApp([], () => json(created, 201));
    const user = userEvent.setup();

    const select = screen.getByLabelText("優先度") as HTMLSelectElement;
    expect(select.value).toBe("medium");

    await user.type(screen.getByPlaceholderText("やることを入力"), "新しいタスク");
    await user.click(screen.getByRole("button", { name: "追加" }));

    expect(await screen.findByText("新しいタスク")).toBeTruthy();
    expect(writes()).toEqual([
      { url: "/api/todos", method: "POST", body: { title: "新しいタスク", priority: "medium" } },
    ]);
    expect(fetchMock.mock.calls.at(-1)?.[1]?.headers).toMatchObject({
      "Content-Type": "application/json",
    });
    expect((screen.getByPlaceholderText("やることを入力") as HTMLInputElement).value).toBe("");
    expect(select.value).toBe("medium");
    expect(screen.getByText("残り 1 件")).toBeTruthy();
  });

  it("優先度を選んで追加すると body に反映され、追加後は medium に戻る", async () => {
    await renderApp([], (_u, init) =>
      json(todo({ id: "n1", title: "急ぎ", priority: JSON.parse(init!.body as string).priority }), 201),
    );
    const user = userEvent.setup();
    const select = screen.getByLabelText("優先度") as HTMLSelectElement;

    expect(
      Array.from(select.options).map((o) => [o.value, o.textContent]),
    ).toEqual([
      ["high", "優先度: 高"],
      ["medium", "優先度: 中"],
      ["low", "優先度: 低"],
    ]);

    await user.selectOptions(select, "high");
    expect(select.value).toBe("high");
    await user.type(screen.getByPlaceholderText("やることを入力"), "急ぎ");
    await user.click(screen.getByRole("button", { name: "追加" }));

    await screen.findByText("急ぎ");
    expect(writes()[0].body).toEqual({ title: "急ぎ", priority: "high" });
    expect(select.value).toBe("medium");
    expect((screen.getByLabelText("急ぎ の優先度") as HTMLSelectElement).value).toBe("high");
  });

  it("空・空白だけのタイトルは送信されない", async () => {
    await renderApp([]);
    const user = userEvent.setup();
    const button = screen.getByRole("button", { name: "追加" }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);

    const input = screen.getByPlaceholderText("やることを入力");
    await user.type(input, "   ");
    expect(button.disabled).toBe(true);
    await user.type(input, "{Enter}");
    await user.click(button);

    expect(writes()).toEqual([]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("入力欄は maxLength 200 を持つ", async () => {
    await renderApp([]);
    expect((screen.getByPlaceholderText("やることを入力") as HTMLInputElement).maxLength).toBe(200);
  });

  it("追加が 400 で失敗したらエラーを表示し、入力は保持され一覧は変わらない", async () => {
    await renderApp([], () => json({ error: "priority must be one of high, medium, low" }, 400));
    const user = userEvent.setup();
    await user.type(screen.getByPlaceholderText("やることを入力"), "失敗するタスク");
    await user.click(screen.getByRole("button", { name: "追加" }));

    expect((await screen.findByRole("alert")).textContent).toBe(
      "priority must be one of high, medium, low",
    );
    expect((screen.getByPlaceholderText("やることを入力") as HTMLInputElement).value).toBe(
      "失敗するタスク",
    );
    expect(screen.queryByRole("listitem")).toBeNull();
  });

  it("次の操作を始めるとエラー表示が消える", async () => {
    let n = 0;
    await renderApp([], () =>
      n++ === 0 ? json({ error: "internal error" }, 500) : json(todo({ id: "a", title: "再試行" }), 201),
    );
    const user = userEvent.setup();
    await user.type(screen.getByPlaceholderText("やることを入力"), "再試行");
    await user.click(screen.getByRole("button", { name: "追加" }));
    expect((await screen.findByRole("alert")).textContent).toBe("internal error");

    await user.click(screen.getByRole("button", { name: "追加" }));
    await screen.findByText("再試行");
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("優先度の変更", () => {
  it("行のセレクトを変えると PATCH { priority } を送り、表示を更新する", async () => {
    const a = todo({ id: "a", title: "A", priority: "medium" });
    const b = todo({ id: "b", title: "B", priority: "low" });
    await renderApp([a, b], (_u, init) =>
      json({ ...a, ...JSON.parse(init!.body as string) }),
    );
    const user = userEvent.setup();
    const select = screen.getByLabelText("A の優先度") as HTMLSelectElement;
    expect(Array.from(select.options).map((o) => o.textContent)).toEqual(["高", "中", "低"]);

    await user.selectOptions(select, "high");

    await waitFor(() => expect(select.value).toBe("high"));
    expect(writes()).toEqual([{ url: "/api/todos/a", method: "PATCH", body: { priority: "high" } }]);
    expect((screen.getByLabelText("B の優先度") as HTMLSelectElement).value).toBe("low");
  });

  it("PATCH が失敗するとエラーを表示し、優先度は元のまま", async () => {
    await renderApp([todo({ id: "a", title: "A" })], () =>
      json({ error: "priority must be one of high, medium, low" }, 400),
    );
    const user = userEvent.setup();
    const select = screen.getByLabelText("A の優先度") as HTMLSelectElement;
    await user.selectOptions(select, "low");

    expect((await screen.findByRole("alert")).textContent).toBe(
      "priority must be one of high, medium, low",
    );
    expect(select.value).toBe("medium");
  });
});

describe("完了切り替え", () => {
  it("チェックすると PATCH { done: true } を送り、残り件数が減る", async () => {
    const a = todo({ id: "a", title: "A" });
    await renderApp([a, todo({ id: "b", title: "B" })], (_u, init) =>
      json({ ...a, ...JSON.parse(init!.body as string) }),
    );
    const user = userEvent.setup();
    expect(screen.getByText("残り 2 件")).toBeTruthy();

    const cb = screen.getByRole("checkbox", { name: "A を完了にする" }) as HTMLInputElement;
    await user.click(cb);

    await screen.findByText("残り 1 件");
    expect(cb.checked).toBe(true);
    expect(writes()).toEqual([{ url: "/api/todos/a", method: "PATCH", body: { done: true } }]);
  });

  it("完了済みを外すと PATCH { done: false } を送る", async () => {
    const a = todo({ id: "a", title: "A", done: true });
    await renderApp([a], (_u, init) => json({ ...a, ...JSON.parse(init!.body as string) }));
    const user = userEvent.setup();
    await user.click(screen.getByRole("checkbox", { name: "A を完了にする" }));
    await screen.findByText("残り 1 件");
    expect(writes()[0].body).toEqual({ done: false });
  });
});

describe("編集（ダブルクリック）", () => {
  const setup = async (handler?: Handler) => {
    const a = todo({ id: "a", title: "元のタイトル" });
    const fallback: Handler = (_u, init) => json({ ...a, ...JSON.parse(init!.body as string) });
    await renderApp([a, todo({ id: "b", title: "別のタスク" })], handler ?? fallback);
    const user = userEvent.setup();
    await user.dblClick(screen.getByText("元のタイトル"));
    const input = screen.getByDisplayValue("元のタイトル") as HTMLInputElement;
    return { user, input };
  };

  it("ダブルクリックで入力欄になり、フォーカスされる", async () => {
    const { input } = await setup();
    expect(document.activeElement).toBe(input);
    expect(input.maxLength).toBe(200);
  });

  it("Enter で PATCH { title } を送り、表示を更新する", async () => {
    const { user, input } = await setup();
    await user.clear(input);
    await user.type(input, "新しいタイトル{Enter}");
    expect(await screen.findByText("新しいタイトル")).toBeTruthy();
    expect(writes()).toEqual([
      { url: "/api/todos/a", method: "PATCH", body: { title: "新しいタイトル" } },
    ]);
  });

  it("blur でも保存する", async () => {
    const { user, input } = await setup();
    await user.clear(input);
    await user.type(input, "blur で保存");
    await user.tab();
    expect(await screen.findByText("blur で保存")).toBeTruthy();
    expect(writes()).toHaveLength(1);
    expect(writes()[0].body).toEqual({ title: "blur で保存" });
  });

  it("Escape では保存せず元のタイトルに戻る", async () => {
    const { user, input } = await setup();
    await user.clear(input);
    await user.type(input, "破棄される{Escape}");
    expect(screen.getByText("元のタイトル")).toBeTruthy();
    expect(screen.queryByDisplayValue("破棄される")).toBeNull();
    expect(writes()).toEqual([]);
  });

  it("空白だけにして Enter しても送信されない", async () => {
    const { user, input } = await setup();
    await user.clear(input);
    await user.type(input, "   {Enter}");
    expect(screen.getByText("元のタイトル")).toBeTruthy();
    expect(writes()).toEqual([]);
  });

  it("変更なしで Enter しても送信されない", async () => {
    const { user } = await setup();
    await user.keyboard("{Enter}");
    expect(screen.getByText("元のタイトル")).toBeTruthy();
    expect(writes()).toEqual([]);
  });

  it("保存失敗時はエラーを表示し、元のタイトルのまま", async () => {
    const { user, input } = await setup(() => json({ error: "title is too long" }, 400));
    await user.clear(input);
    await user.type(input, "ダメ{Enter}");
    expect((await screen.findByRole("alert")).textContent).toBe("title is too long");
    expect(screen.getByText("元のタイトル")).toBeTruthy();
  });
});

describe("削除", () => {
  it("DELETE を送り（204・ボディなし）、その行だけ消える", async () => {
    await renderApp(
      [todo({ id: "a", title: "A" }), todo({ id: "b", title: "B" })],
      () => new Response(null, { status: 204 }),
    );
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "A を削除" }));

    await waitFor(() => expect(screen.queryByText("A")).toBeNull());
    expect(screen.getByText("B")).toBeTruthy();
    expect(writes()).toEqual([{ url: "/api/todos/a", method: "DELETE", body: undefined }]);
    expect(screen.getByText("残り 1 件")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("404 のときはエラーを表示し、行は残る", async () => {
    await renderApp([todo({ id: "a", title: "A" })], () => json({ error: "todo not found" }, 404));
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "A を削除" }));
    expect((await screen.findByRole("alert")).textContent).toBe("todo not found");
    expect(screen.getByText("A")).toBeTruthy();
  });
});

describe("フィルター", () => {
  const items = [
    todo({ id: "a", title: "未完了タスク" }),
    todo({ id: "b", title: "完了タスク", done: true }),
  ];

  it("すべて／未完了／完了で表示を切り替える（追加の fetch はしない）", async () => {
    await renderApp(items);
    const user = userEvent.setup();
    expect(screen.getByText("未完了タスク")).toBeTruthy();
    expect(screen.getByText("完了タスク")).toBeTruthy();
    expect(screen.getByText("残り 1 件")).toBeTruthy();

    await user.click(screen.getByRole("button", { name: "未完了" }));
    expect(screen.getByText("未完了タスク")).toBeTruthy();
    expect(screen.queryByText("完了タスク")).toBeNull();

    await user.click(screen.getByRole("button", { name: "完了" }));
    expect(screen.queryByText("未完了タスク")).toBeNull();
    expect(screen.getByText("完了タスク")).toBeTruthy();

    await user.click(screen.getByRole("button", { name: "すべて" }));
    expect(screen.getByText("未完了タスク")).toBeTruthy();
    expect(screen.getByText("完了タスク")).toBeTruthy();

    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("該当がないフィルターでは空メッセージを表示し、残り件数は全体から数える", async () => {
    await renderApp([todo({ id: "a", title: "A" })]);
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "完了" }));
    expect(screen.getByText("Todo はありません")).toBeTruthy();
    expect(screen.getByText("残り 1 件")).toBeTruthy();
  });
});
