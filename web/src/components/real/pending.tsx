export function PendingModule({ title }: { title: string }) {
  return (
    <section className="space-y-4">
      <h1 className="text-2xl font-semibold">{title}</h1>
      <p role="status">
        此模块的真实服务尚未接入，暂不可用。不会使用演示数据或合成执行结果代替。
      </p>
    </section>
  );
}
