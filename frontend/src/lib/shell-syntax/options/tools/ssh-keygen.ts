import { o, tool } from "../types";

// https://man.openbsd.org/ssh-keygen (OpenBSD manual page, read 2026-12-09)
// -M (generate or screen), -Y (sign, verify, ...), -V, -Z and the certificate and FIDO options are left out.

export default tool("man ssh-keygen", "https://man.openbsd.org/ssh-keygen", [
  o(
    "-A",
    "Generate host keys of all default key types (rsa, ecdsa, mldsa44-ed25519, mldsa87_p384 and ed25519) if they do not already exist",
  ),
  o(
    "-a",
    "When saving a private key, this option specifies the number of KDF (key derivation function, currently bcrypt_pbkdf(3)) rounds used",
    "value",
  ),
  o("-B", "Show the bubblebabble digest of specified private or public key file"),
  o("-b", "Specifies the number of bits in the key to create", "value"),
  o("-C", "Provides a new comment", "value"),
  o("-c", "Requests changing the comment in the private and public key files"),
  o("-E", "Specifies the hash algorithm used when displaying key fingerprints", "value"),
  o(
    "-e",
    "This option will read a private or public OpenSSH key file and print to stdout a public key in one of the formats specified by the -m option",
  ),
  o(
    "-F",
    "Search for the specified hostname (with optional port number) in a known_hosts file, listing any occurrences found",
    "value",
  ),
  o("-f", "Specifies the filename of the key file", "value"),
  o("-H", "Hash a known_hosts file"),
  o(
    "-i",
    "This option will read an unencrypted private (or public) key file in the format specified by the -m option and print an OpenSSH compatible private (or public) key to stdout",
  ),
  o("-l", "Show fingerprint of specified public key file"),
  o(
    "-m",
    "Specify a key format for key generation, the -i (import), -e (export) conversion options, and the -p change passphrase operation",
    "value",
  ),
  o("-N", "Provides the new passphrase", "value"),
  o(
    "-n",
    "Specify one or more principals (user or host names) to be included in a certificate when signing a key",
    "value",
  ),
  o("-P", "Provides the (old) passphrase", "value"),
  o("-p", "Requests changing the passphrase of a private key file instead of creating a new private key"),
  o("-q", "Silence ssh-keygen"),
  o(
    "-R",
    "Removes all keys belonging to the specified hostname (with optional port number) from a known_hosts file",
    "value",
  ),
  o("-r", "Print the SSHFP fingerprint resource record named hostname for the specified public key file", "value"),
  o("-t", "Specifies the type of key to create", "value"),
  o("-v", "Verbose mode"),
  o("-y", "This option will read a private OpenSSH format file and print an OpenSSH public key to stdout"),
]);
