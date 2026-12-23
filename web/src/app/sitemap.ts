import { catalog, origin, publicSite, pages } from "@/lib/api/public";
import { indexEntries } from "@/lib/discovery";
export const dynamic = "force-dynamic";
export default async function sitemap() {
  const [site, list, articles] = await Promise.all([
    publicSite(),
    pages(),
    catalog(),
  ]);
  return indexEntries(site, list, articles).map(({ path }) => ({
    url: origin() + path,
  }));
}
