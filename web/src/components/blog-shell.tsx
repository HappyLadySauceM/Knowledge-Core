import { MediaImage } from "@/components/media-image";
import { Layers } from "lucide-react";
import type { Article, Site, Term, PageSummary, Friend } from "@/lib/api/types";
import { HomeHeader } from "./home-hero";
import { NavigationLink, SiteNavigation } from "./site-navigation";
import { ReaderMenu } from "./reader-menu";
import { ThemeToggle } from "./theme-toggle";
import { SiteFooter } from "./site-footer";
import { Chat } from "./chat";
import { QuickSearch } from "./reading-tools";
import { file } from "./blog-home";

export function BlogShell({
  site,
  all,
  names,
  directory,
  friends,
  signedIn,
  slug,
  shared = false,
  children,
}: {
  site: Site;
  all: Article[];
  names: Term[];
  directory: PageSummary[];
  friends: Friend[];
  signedIn: boolean;
  slug?: string;
  shared?: boolean;
  children: React.ReactNode;
}) {
  const Header = shared ? HomeHeader : "header";
  return (
    <div className={shared ? "journal with-hero" : "journal"}>
      <Header>
        <NavigationLink className="wordmark" href="/">
          {!site.logo_asset_id && <Layers />}
          {site.logo_asset_id && (
            <MediaImage
              width={34}
              height={34}
              src={file(site.logo_asset_id)}
              alt=""
            />
          )}
          {site.title}
        </NavigationLink>
        <SiteNavigation links={site.navigation ?? []} />
        <div className="flex items-center gap-1 sm:gap-4">
          <div className="grid h-10 w-13 shrink-0 place-items-center">
            <ReaderMenu signedIn={signedIn} />
          </div>
          <Chat slug={slug} />
          <QuickSearch />
          <ThemeToggle />
        </div>
      </Header>
      <main id="feed">{children}</main>
      <footer>
        <SiteFooter
          articles={all.slice(0, 3).map(({ slug, title }) => ({ slug, title }))}
          terms={names}
          pages={directory}
          friends={friends.map(({ id, name, url }) => ({ id, name, url }))}
          site={site}
        />
      </footer>
    </div>
  );
}
