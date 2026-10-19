import { Tasks } from "@/components/real/tasks";
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ group?: string; message?: string }>;
}) {
  const query = await searchParams;
  const source =
    typeof query.group === "string" && typeof query.message === "string"
      ? { group_id: query.group, message_id: query.message }
      : undefined;
  return (
    <Tasks
      key={source ? source.group_id + source.message_id : "tasks"}
      source={source}
    />
  );
}
