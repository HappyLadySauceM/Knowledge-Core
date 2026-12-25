import Blog, { generateMetadata as blogMetadata } from "../[...path]/page";

type Props = {
  params: Promise<{ slug?: string[] }>;
  searchParams: Promise<{ page?: string }>;
};

export function listing(section: "categories" | "tags" | "archives") {
  function listingProps({ params, searchParams }: Props) {
    return {
      params: params.then(({ slug = [] }) => ({ path: [section, ...slug] })),
      searchParams,
    };
  }

  function generateMetadata(props: Props) {
    return blogMetadata(listingProps(props));
  }

  function Page(props: Props) {
    return Blog(listingProps(props));
  }

  return { Page, generateMetadata };
}
