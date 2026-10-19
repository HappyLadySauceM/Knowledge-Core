import { Document } from "@/components/real/documents";
export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return <Document id={(await params).id} />;
}
