import { DocumentEditor } from "@/components/document-editor";
export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <DocumentEditor key={id} id={id} />;
}
