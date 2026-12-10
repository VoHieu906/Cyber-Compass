import { o } from "../../types";

const IMAGES = [
  o("-a --all", "Show all images (by default filter out the intermediate image layers)."),
  o("--digests", "Show image digests"),
  o("-f --filter", "Provide filter values.", "value"),
  o("--format", "Change the default output format.", "value"),
  o("--history", "Display the history of image names."),
  o("--no-trunc", "Do not truncate the output (default false)."),
  o("-n --noheading", "Omit the table headings from the listing."),
  o("-q --quiet", "Lists only the image IDs."),
  o("--sort", "Sort by created, id, repository, size or tag (default: created)", "value"),
];

export default IMAGES;
