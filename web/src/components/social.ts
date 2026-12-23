import {
  FaEnvelope,
  FaWeibo,
  FaFacebookF,
  FaRss,
  FaGithub,
  FaBilibili,
  FaTiktok,
  FaCreativeCommons,
  FaGlobe,
  FaLink,
} from "react-icons/fa6";
import type { Site, Social } from "@/lib/api/types";

export const platforms = {
  email: ["邮箱", FaEnvelope, "#3378bd"],
  weibo: ["微博", FaWeibo, "#db3528"],
  facebook: ["Facebook", FaFacebookF, "#1877f2"],
  rss: ["RSS", FaRss, "#e4610c"],
  github: ["GitHub", FaGithub, "#6445ab"],
  bilibili: ["哔哩哔哩", FaBilibili, "#de467a"],
  douyin: ["抖音", FaTiktok, "#13171c"],
  cc: ["Creative Commons", FaCreativeCommons, "#337443"],
  website: ["网站", FaGlobe, "#007f82"],
  custom: ["自定义", FaLink, "#586cc8"],
} as const;

export function socialLinks(site: Site): Social[] {
  if (site.social_links != null) return site.social_links;
  const links: Social[] = [];
  if (site.github)
    links.push({
      platform: "github",
      label: "站主 GitHub",
      url: site.github,
      enabled: true,
    });
  if (site.website)
    links.push({
      platform: "website",
      label: "站主网站",
      url: site.website,
      enabled: true,
    });
  return links;
}
