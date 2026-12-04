# History

CyberCompass was first built (Phases 1 to 7 and features F1 to F7, November 2026) with a PHP backend. In F8 (29 November to 4 December 2026) the backend was rewritten as one Go program: Phases 0 to 12, one module at a time, each module's rules first written into [ARCHITECTURE.md](ARCHITECTURE.md) §6 and §7, then implemented and tested. The frontend, the content and the API shapes were kept; the owner decisions of that work are D82 to D89 in the ARCHITECTURE decision table.

The last commit of the PHP version is the git tag `php-final`. It is reading material only and nothing depends on it. Detailed reports of each phase are in the git history before this commit.

What carried over unchanged: every content file (now YAML in `backend/content/`, checked by `backend/test/golden`), the lesson section ids, the block types and the whole frontend.

The PHP-free cleanup (2026-12-04) removed the Laravel reference fixture (`test/oracle`, replaced by `test/golden`), squashed the migrations into one baseline, moved the text rules into `platform/texts` (ARCHITECTURE §6.11) and rewrote the docs. Existing content, media and frontend features were verified unchanged by exporting all content (YAML and packages) before and after and comparing.
