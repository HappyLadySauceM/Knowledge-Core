import { listing } from "../../listing";

export const dynamic = "force-dynamic";
const { Page, generateMetadata } = listing("categories");
export { Page as default, generateMetadata };
