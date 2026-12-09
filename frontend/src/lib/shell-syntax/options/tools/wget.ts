import { o, tool } from "../types";

// https://manpages.debian.org/bookworm/wget/wget.1.en.html (GNU Wget, read 2026-12-09).
// The page writes long options as --name=value; a few short ones (-nv, -nc, -nd, -nH, -np) are two-letter spellings
// that the page lists as options of their own, so they are listed whole.
export default tool("man wget", "https://manpages.debian.org/bookworm/wget/wget.1.en.html", [
  o("-V --version", "Display the version of Wget"),
  o("-h --help", "Print a help message describing all of Wget's command-line options"),
  o("-b --background", "Go to background immediately after startup"),
  o("-e --execute", "Execute command as if it were a part of .wgetrc", "value"),
  o("-o --output-file", "Log all messages to logfile", "value"),
  o("-a --append-output", "Append to logfile", "value"),
  o(
    "-d --debug",
    "Turn on debug output, meaning various information important to the developers of Wget if it does not work properly",
  ),
  o("-q --quiet", "Turn off Wget's output"),
  o("-v --verbose", "Turn on verbose output, with all the available data"),
  o(
    "-nv --no-verbose",
    "Turn off verbose without being completely quiet (use -q for that), which means that error messages and basic information still get printed",
  ),
  o("-i --input-file", "Read URLs from a local or external file", "value"),
  o("-t --tries", "Set number of tries to number", "value"),
  o(
    "-O --output-document",
    "The documents will not be written to the appropriate files, but all will be concatenated together and written to file",
    "value",
  ),
  o(
    "-nc --no-clobber",
    "If a file is downloaded more than once in the same directory, Wget's behavior depends on a few options, including -nc",
  ),
  o("-c --continue", "Continue getting a partially-downloaded file"),
  o("-N --timestamping", "Turn on time-stamping"),
  o("-S --server-response", "Print the headers sent by HTTP servers and responses sent by FTP servers"),
  o(
    "--spider",
    "When invoked with this option, Wget will behave as a Web spider, which means that it will not download the pages, just check that they are there",
  ),
  o("-T --timeout", "Set the network timeout to seconds seconds", "value"),
  o("--connect-timeout", "Set the connect timeout to seconds seconds", "value"),
  o("--limit-rate", "Limit the download speed to amount bytes per second", "value"),
  o("-w --wait", "Wait the specified number of seconds between the retrievals", "value"),
  o("--no-proxy", "Don't use proxies, even if the appropriate *_proxy environment variable is defined"),
  o("-Q --quota", "Specify download quota for automatic retrievals", "value"),
  o("-4 --inet4-only -6 --inet6-only", "Force connecting to IPv4 or IPv6 addresses"),
  o("--retry-connrefused", 'Consider "connection refused" a transient error and try again'),
  o(
    "--user --password",
    "Specify the username user and password password for both FTP and HTTP file retrieval",
    "value",
  ),
  o("-nd --no-directories", "Do not create a hierarchy of directories when retrieving recursively"),
  o("-nH --no-host-directories", "Disable generation of host-prefixed directories"),
  o("--cut-dirs", "Ignore number directory components", "value"),
  o("-P --directory-prefix", "Set directory prefix to prefix", "value"),
  o("--http-user --http-password", "Specify the username user and password password on an HTTP server", "value"),
  o("--header", "Send header-line along with the rest of the headers in each HTTP request", "value"),
  o(
    "--post-data --post-file",
    "Use POST as the method for all HTTP requests and send the specified data in the request body",
    "value",
  ),
  o("--user-agent", "Identify as agent-string to the HTTP server", "value"),
  o("--referer", "Include `Referer: url' header in HTTP request", "value"),
  o("--max-redirect", "Specifies the maximum number of redirections to follow for a resource", "value"),
  o("--no-check-certificate", "Don't check the server certificate against the available certificate authorities"),
  o(
    "--ca-certificate",
    'Use file as the file with the bundle of certificate authorities ("CA") to verify the peers',
    "value",
  ),
  o("--https-only", "When in recursive mode, only HTTPS links are followed"),
  o("--show-progress", "Force wget to display the progress bar in any verbosity"),
  o("-r --recursive", "Turn on recursive retrieving"),
  o("-l --level", "Set the maximum number of subdirectories that Wget will recurse into to depth", "value"),
  o(
    "-k --convert-links",
    "After the download is complete, convert the links in the document to make them suitable for local viewing",
  ),
  o(
    "-p --page-requisites",
    "This option causes Wget to download all the files that are necessary to properly display a given HTML page",
  ),
  o("-np --no-parent", "Do not ever ascend to the parent directory when retrieving recursively"),
  o(
    "-A --accept -R --reject",
    "Specify comma-separated lists of file name suffixes or patterns to accept or reject",
    "value",
  ),
  o("-m --mirror", "Turn on options suitable for mirroring"),
  o("-H --span-hosts", "Enable spanning across hosts when doing recursive retrieving"),
]);
