import { o, tool } from "../types";

// https://curl.se/docs/manpage.html (the page says it describes curl 8.24.1, read 2026-12-09)
// curl has hundreds of options; these are about thirty of the most used. The page prefixes many
// sentences with the protocols they apply to, such as "(HTTP)": that tag is left out. -b is left out
// (its first sentence only says it has two functions).

export default tool("man curl", "https://curl.se/docs/manpage.html", [
  o("-v --verbose", "Make curl output verbose information during the operation"),
  o(
    "-L --location",
    "If the server reports that the requested page has moved to a different location (indicated with a Location: header and a 3XX response code), this option makes curl redo the request to the new place",
  ),
  o("--max-redirs", "Set the maximum number of redirections to follow", "value"),
  o("-o --output", "Write output to the given file instead of stdout", "value"),
  o("-O --remote-name", "Write output to a local file named like the remote file we get"),
  o(
    "-J --remote-header-name",
    "Tell the --remote-name option to use the server-specified Content-Disposition filename instead of extracting a filename from the URL",
  ),
  o(
    "--output-dir",
    "Specify the directory in which files should be stored, when --remote-name or --output are used",
    "value",
  ),
  o("-s --silent", "Silent or quiet mode"),
  o("-S --show-error", "When used with --silent, it makes curl show an error message if it fails"),
  o("-X --request", "Change the method to use when starting the transfer", "value"),
  o("-H --header", "Extra header to include in information sent", "value"),
  o("-d --data", "Send the specified data to a server", "value"),
  o("--data-raw", "Post data similarly to --data but without the special interpretation of the @ character", "value"),
  o("--data-binary", "Post data exactly as specified with no extra processing whatsoever", "value"),
  o(
    "--data-urlencode",
    "Post data, similar to the other --data options with the exception that this performs URL-encoding",
    "value",
  ),
  o("--json", "Send the specified JSON data in a POST request to the HTTP server", "value"),
  o("-F --form", "emulate a filled-in form in which a user has pressed the submit button", "value"),
  o("-I --head", "Fetch the headers only"),
  o("-i --show-headers", "Show response headers in the output"),
  o("-D --dump-header", "Write the received protocol headers to the specified file", "value"),
  o("-k --insecure", "This option makes curl skip the verification step and proceed without checking"),
  o("--cacert", "Use the specified certificate file to verify the peer", "value"),
  o("-u --user", "Specify the username and password to use for server authentication", "value"),
  o("-A --user-agent", "Specify the User-Agent string to send to the HTTP server", "value"),
  o("-e --referer", "Set the referrer URL in the HTTP request", "value"),
  o(
    "-f --fail",
    "Fail with error code 22 and with no response body output at all for HTTP transfers returning HTTP response codes at 400 or greater",
  ),
  o("--fail-with-body", "Return an error on server errors where the HTTP response code is 400 or greater)"),
  o("-m --max-time", "Set the maximum time in seconds that you allow each transfer to take", "value"),
  o("--connect-timeout", "Maximum time in seconds that you allow curl's connection to take", "value"),
  o(
    "--retry",
    "If a transient error is returned when curl tries to perform a transfer, it retries this number of times before giving up",
    "value",
  ),
  o("-w --write-out", "Make curl display information on stdout after a completed transfer", "value"),
  o("-x --proxy", "Use the specified proxy", "value"),
  o("-T --upload-file", "Upload the specified local file to the remote URL", "value"),
  o("-C --continue-at", "Resume a previous transfer from the given byte offset", "value"),
  o("--limit-rate", "Specify the maximum transfer rate you want curl to use - for both downloads and uploads", "value"),
  o(
    "--compressed",
    "Request a compressed response using one of the algorithms curl supports, and automatically decompress the content",
  ),
  o("-K --config", "Specify a text file to read curl arguments from", "value"),
  o("-g --globoff", "Switch off the URL globbing function"),
  o("--resolve", "Provide a custom address for a specific host and port pair", "value"),
  o("-4 --ipv4", "Request only IPv4 addresses when resolving hostnames, and not for example any IPv6"),
  o("-6 --ipv6", "Request only IPv6 addresses when resolving hostnames, and not for example any IPv4"),
  o("-h --help", "Usage help"),
  o("-V --version", "Display information about curl and the libcurl version it uses"),
]);
