"use client";
import { Switch } from "radix-ui";
import type { ComponentProps } from "react";

export function SettingSwitch(
  props: Pick<
    ComponentProps<typeof Switch.Root>,
    "aria-label" | "checked" | "onCheckedChange" | "disabled" | "name"
  >,
) {
  return (
    <Switch.Root
      className="group/switch inline-flex h-10 w-11 shrink-0 items-center justify-center rounded-full p-0 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
      {...props}
    >
      <span className="flex h-6 w-11 items-center rounded-full bg-muted-foreground/50 p-0.5 transition-colors duration-200 group-hover/switch:bg-muted-foreground/65 group-focus-visible/switch:ring-2 group-focus-visible/switch:ring-primary group-focus-visible/switch:ring-offset-2 group-focus-visible/switch:ring-offset-card group-data-[state=checked]/switch:bg-primary group-data-[state=checked]/switch:group-hover/switch:bg-primary/90 motion-reduce:transition-none">
        <Switch.Thumb className="size-5 rounded-full bg-white shadow-sm transition-transform duration-200 ease-out data-[state=checked]:translate-x-5 motion-reduce:transition-none" />
      </span>
    </Switch.Root>
  );
}
