import { Knowledge } from "@/components/real/knowledge";
export default async function KnowledgePage({
  searchParams,
}: {
  searchParams: Promise<{ group?: string }>;
}) {
  const { group } = await searchParams;
  return <Knowledge sourceGroupID={group} />;
}
