import { cookies } from "next/headers";
import { BlogShell } from "@/components/blog-shell";
import { Rail } from "@/components/blog-home";
import { HomeHero } from "@/components/home-hero";
import { FriendPage } from "@/components/friends";
import { PageContent } from "@/components/page-content";
import { defaultHero, heroSlug } from "@/lib/home-hero";
import { publishedSite } from "@/lib/pages";
import {
  catalog,
  terms,
  friendLinks,
  origin,
  pages,
  publicPage,
  publicSite,
  PublicAPIError,
} from "@/lib/api/public";

export default async function HomeLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const [config, directory, all, names, jar] = await Promise.all([
    publicSite(),
    pages(),
    catalog("",true),
    terms(),
    cookies(),
  ]);
  const site = publishedSite(config, directory);
  async function publishedHero(slug: string) {
    try {
      return await publicPage(slug);
    } catch (error) {
      if (error instanceof PublicAPIError && error.status === 404) return null;
      throw error;
    }
  }
  let display = directory.some((p) => p.slug === heroSlug)
    ? await publishedHero(heroSlug)
    : null;
  if (display?.format === "hero-link") {
    const target = directory.find(
      (p) => p.id === display?.source && p.slug !== heroSlug,
    );
    const linked = target && (await publishedHero(target.slug));
    display =
      linked && linked.id === target?.id && linked.format !== "hero-link"
        ? linked
        : null;
  }
  const page = display ?? defaultHero(site.title, site.subtitle);
  const markdown = page.format === "markdown";
  return (
    <HomeHero
      animations={site.home_animations ?? true}
      intro={
        <PageContent
          page={page}
          hero
          posts={
            markdown
              ? all.map(({ title, slug }) => ({ title, slug }))
              : undefined
          }
          friendBlock={
            markdown &&
            page.source.includes("{{friends}}") && (
              <FriendPage
                embedded
                site={site}
                friends={await friendLinks()}
                origin={origin()}
              />
            )
          }
        />
      }
    >
      <BlogShell
        shared
        site={site}
        all={all}
        names={names}
        directory={directory}
        signedIn={jar.has("__Host-kc_session")}
        friends={
          site.footer_links.some(
            (link) => link.preview && link.url === "/links",
          )
            ? await friendLinks()
            : []
        }
      >
        <div className="feed">
          <div>{children}</div>
          <Rail site={site} all={all} names={names} />
        </div>
      </BlogShell>
    </HomeHero>
  );
}
