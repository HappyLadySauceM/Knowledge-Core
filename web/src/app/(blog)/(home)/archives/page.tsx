import { listing } from "../listing";

export const dynamic = "force-dynamic";
const { Page, generateMetadata } = listing("archives");
export { Page as default, generateMetadata };
