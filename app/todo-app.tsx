"use client";

import { useEffect, useState, type FormEvent } from "react";

type Todo = {
  id: string;
  title: string;
  done: boolean;
  createdAt: string;
};

async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: { "Content-Type": "application/json", ...init?.headers },
  });
  if (!res.ok) {
    const body = await res.json().catch(() => null);
    throw new Error(body?.error ?? `HTTP ${res.status}`);
  }
  return (res.status === 204 ? undefined : await res.json()) as T;
}

type Filter = "all" | "active" | "done";

export default function TodoApp() {
  const [todos, setTodos] = useState<Todo[] | null>(null);
  const [title, setTitle] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editTitle, setEditTitle] = useState("");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api<Todo[]>("/api/todos")
      .then(setTodos)
      .catch((e: Error) => setError(e.message));
  }, []);

  const run = async (fn: () => Promise<void>) => {
    setError(null);
    try {
      await fn();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const addTodo = (e: FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    run(async () => {
      const t = await api<Todo>("/api/todos", {
        method: "POST",
        body: JSON.stringify({ title }),
      });
      setTodos((prev) => [...(prev ?? []), t]);
      setTitle("");
    });
  };

  const updateTodo = (id: string, patch: Partial<Pick<Todo, "title" | "done">>) =>
    run(async () => {
      const t = await api<Todo>(`/api/todos/${id}`, {
        method: "PATCH",
        body: JSON.stringify(patch),
      });
      setTodos((prev) => prev?.map((x) => (x.id === id ? t : x)) ?? null);
    });

  const deleteTodo = (id: string) =>
    run(async () => {
      await api<void>(`/api/todos/${id}`, { method: "DELETE" });
      setTodos((prev) => prev?.filter((x) => x.id !== id) ?? null);
    });

  const saveEdit = (id: string) => {
    setEditingId(null);
    const original = todos?.find((t) => t.id === id);
    if (editTitle.trim() && editTitle.trim() !== original?.title) {
      updateTodo(id, { title: editTitle });
    }
  };

  const visible = (todos ?? []).filter((t) =>
    filter === "all" ? true : filter === "done" ? t.done : !t.done,
  );
  const remaining = (todos ?? []).filter((t) => !t.done).length;

  return (
    <div className="w-full max-w-xl">
      <h1 className="mb-1 text-3xl font-semibold tracking-tight">Todos</h1>
      <p className="mb-6 text-sm text-zinc-500">
        UI: React / API: Go (<code className="font-mono">route.go</code>)
      </p>

      <form onSubmit={addTodo} className="mb-4 flex gap-2">
        <input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="やることを入力"
          maxLength={200}
          className="flex-1 rounded-lg border border-zinc-300 bg-transparent px-3 py-2 outline-none focus:border-zinc-500 dark:border-zinc-700"
        />
        <button
          type="submit"
          disabled={!title.trim()}
          className="rounded-lg bg-foreground px-4 py-2 font-medium text-background disabled:opacity-40"
        >
          追加
        </button>
      </form>

      {error && (
        <p role="alert" className="mb-4 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">
          {error}
        </p>
      )}

      <div className="mb-3 flex items-center justify-between text-sm">
        <span className="text-zinc-500">残り {remaining} 件</span>
        <div className="flex gap-1">
          {(["all", "active", "done"] as const).map((f) => (
            <button
              key={f}
              onClick={() => setFilter(f)}
              className={`rounded-md px-2 py-1 ${
                filter === f ? "bg-zinc-200 dark:bg-zinc-800" : "text-zinc-500"
              }`}
            >
              {{ all: "すべて", active: "未完了", done: "完了" }[f]}
            </button>
          ))}
        </div>
      </div>

      {todos === null && !error ? (
        <p className="text-zinc-500">読み込み中…</p>
      ) : visible.length === 0 ? (
        <p className="py-8 text-center text-zinc-500">Todo はありません</p>
      ) : (
        <ul className="divide-y divide-zinc-200 rounded-lg border border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
          {visible.map((t) => (
            <li key={t.id} className="group flex items-center gap-3 px-3 py-2">
              <input
                type="checkbox"
                checked={t.done}
                onChange={(e) => updateTodo(t.id, { done: e.target.checked })}
                aria-label={`${t.title} を完了にする`}
                className="size-4"
              />
              {editingId === t.id ? (
                <input
                  autoFocus
                  value={editTitle}
                  maxLength={200}
                  onChange={(e) => setEditTitle(e.target.value)}
                  onBlur={() => saveEdit(t.id)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") saveEdit(t.id);
                    if (e.key === "Escape") setEditingId(null);
                  }}
                  className="flex-1 rounded border border-zinc-300 bg-transparent px-1 dark:border-zinc-700"
                />
              ) : (
                <span
                  onDoubleClick={() => {
                    setEditingId(t.id);
                    setEditTitle(t.title);
                  }}
                  title="ダブルクリックで編集"
                  className={`flex-1 break-all ${t.done ? "text-zinc-400 line-through" : ""}`}
                >
                  {t.title}
                </span>
              )}
              <button
                onClick={() => deleteTodo(t.id)}
                aria-label={`${t.title} を削除`}
                className="text-zinc-400 opacity-0 hover:text-red-600 group-hover:opacity-100 focus:opacity-100"
              >
                ✕
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
