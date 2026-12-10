import { o, tool } from "../types";

// https://docs.openssl.org/3.0/man1/openssl-s_client/ and .../openssl-x509/ (OpenSSL 3.0, read 2026-12-09)
// Options are single-dash whole words (-connect, -noout), so style is "words". The subcommand key is the
// word after `openssl` (s_client, x509); the top-level list is empty.
const URL = "https://docs.openssl.org/3.0/man1/openssl-s_client/";
export default tool("man openssl", URL, [], {
  style: "words",
  sub: {
    s_client: [
      o("-help", "Print out a usage message."),
      o("-connect", "This specifies the host and optional port to connect to.", "value"),
      o("-bind", "This specifies the host address and or port to bind as the source for the connection.", "value"),
      o(
        "-proxy",
        "When used with the -connect flag, the program uses the host and port specified with this flag and issues an HTTP CONNECT command to connect to the desired server.",
        "value",
      ),
      o("-4", "Use IPv4 only."),
      o("-6", "Use IPv6 only."),
      o(
        "-servername",
        "Set the TLS SNI (Server Name Indication) extension in the ClientHello message to the given value.",
        "value",
      ),
      o(
        "-noservername",
        "Suppresses sending of the SNI (Server Name Indication) extension in the ClientHello message.",
      ),
      o("-cert", "The client certificate to use, if one is requested by the server.", "value"),
      o("-key", "The client private key to use.", "value"),
      o("-verify", "The verify depth to use.", "value"),
      o(
        "-verify_return_error",
        "Turns on server certificate verification, like with -verify, but returns verification errors instead of continuing.",
      ),
      o(
        "-verifyCAfile",
        "A file in PEM format containing trusted certificates to use for verifying the server's certificate.",
        "value",
      ),
      o(
        "-showcerts",
        "Displays the server certificate list as sent by the server: it only consists of certificates the server has sent (in the order the server has sent them).",
      ),
      o("-state", "Prints out the SSL session states."),
      o("-debug", "Print extensive debugging information including a hex dump of all traffic."),
      o("-msg", "Show protocol messages."),
      o("-trace", "Show verbose trace output of protocol messages."),
      o("-crlf", "This option translated a line feed from the terminal into CR+LF as required by some servers."),
      o("-ign_eof", "Inhibit shutting down the connection when end of file is reached in the input."),
      o("-quiet", "Inhibit printing of session and certificate information."),
      o("-brief", "Only provide a brief summary of connection parameters instead of the normal verbose output."),
      o("-cipher", "This allows the TLSv1.2 and below cipher list sent by the client to be modified.", "value"),
      o("-ciphersuites", "This allows the TLSv1.3 ciphersuites sent by the client to be modified.", "value"),
      o("-starttls", "Send the protocol-specific message(s) to switch to TLS for communication.", "value"),
      o("-status", "Sends a certificate status request to the server (OCSP stapling)."),
      o("-no_ticket", "Disable RFC4507bis session ticket support."),
    ],
    x509: [
      o("-help", "Print out a usage message."),
      o(
        "-in",
        "This specifies the input to read a certificate from or the input file for reading a certificate request if the -req flag is used.",
        "value",
      ),
      o("-inform", "The input file format; unspecified by default.", "value"),
      o("-out", "This specifies the output filename to write to or standard output by default.", "value"),
      o("-outform", "The output format; the default is PEM.", "value"),
      o("-passin", "The key and certificate file password source.", "value"),
      o("-req", "By default a certificate is expected on input."),
      o("-key", "This option provides the private key for signing a new certificate or certificate request.", "value"),
      o("-nocert", "Do not output a certificate (except for printing as requested by below options)."),
      o("-noout", "This option prevents output except for printing as requested by below options."),
      o("-text", "Prints out the certificate in text form."),
      o(
        "-fingerprint",
        "Calculates and prints the digest of the DER encoded version of the entire certificate (see digest options).",
      ),
      o("-serial", "Prints the certificate serial number."),
      o("-startdate", "Prints out the start date of the certificate, that is the notBefore date."),
      o("-enddate", "Prints out the expiry date of the certificate, that is the notAfter date."),
      o("-dates", "Prints out the start and expiry dates of a certificate."),
      o("-subject", "Prints the subject name."),
      o("-issuer", "Prints the issuer name."),
      o("-nameopt", "This specifies how the subject or issuer names are displayed.", "value"),
      o("-email", "Prints the email address(es) if any."),
      o("-ext", "Prints out the certificate extensions in text form.", "value"),
      o("-pubkey", "Prints the certificate's SubjectPublicKeyInfo block in PEM format."),
      o("-modulus", "This option prints out the value of the modulus of the public key contained in the certificate."),
      o(
        "-checkend",
        "Checks if the certificate expires within the next arg seconds and exits nonzero if yes it will expire or zero if not.",
        "value",
      ),
      o("-checkhost", "Check that the certificate matches the specified host.", "value"),
      o("-days", "Specifies the number of days until a newly generated certificate expires.", "value"),
      o("-subj", "When a certificate is created set its subject name to the given value.", "value"),
    ],
  },
  subUrl: {
    s_client: "https://docs.openssl.org/3.0/man1/openssl-s_client/",
    x509: "https://docs.openssl.org/3.0/man1/openssl-x509/",
  },
});
