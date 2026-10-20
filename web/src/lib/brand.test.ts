import { expect, it } from "vitest";
import { brandForeground } from "./brand";

it.each([
  ["#ffffff", "#000000"],
  ["#000000", "#ffffff"],
  ["#2563eb", "#ffffff"],
  ["#FFFF00", "#000000"],
  ["invalid", "#ffffff"],
])("uses a readable foreground for brand %s", (color, foreground) => {
  expect(brandForeground(color)).toBe(foreground);
});
