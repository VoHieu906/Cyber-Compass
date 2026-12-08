/*
 * Items that may carry an icon (D96) are written as a plain string or as an object: a `steps` item is
 * `string | {text, icon}` and a `comparison` column is `string | {label, icon}`. The editors read and write them
 * through these helpers, so changing the text keeps the icon and clearing the icon gives back a plain string.
 */
export type Iconed<K extends string> = string | ({ [P in K]: string } & { icon?: string });

export const iconedText = <K extends string>(item: Iconed<NoInfer<K>>, key: K): string =>
  typeof item === "string" ? item : (item[key] ?? "");

export const iconedIcon = (item: Iconed<string>): string | undefined =>
  typeof item === "string" ? undefined : item.icon;

/** The item with the given text and icon: a string when there is no icon, otherwise an object. */
export function iconed<K extends string>(key: K, text: string, icon: string | undefined): Iconed<K> {
  return icon ? ({ [key]: text, icon } as { [P in K]: string } & { icon: string }) : text;
}

export const withText = <K extends string>(item: Iconed<NoInfer<K>>, key: K, text: string): Iconed<K> =>
  iconed(key, text, iconedIcon(item));

export const withIcon = <K extends string>(item: Iconed<NoInfer<K>>, key: K, icon: string | undefined): Iconed<K> =>
  iconed(key, iconedText(item, key), icon);
