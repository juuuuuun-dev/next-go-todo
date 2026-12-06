import TodoApp from "./todo-app";

export default function Home() {
  return (
    <main className="flex flex-1 justify-center bg-zinc-50 px-4 py-16 font-sans dark:bg-black">
      <TodoApp />
    </main>
  );
}
