import { describe, expect, it } from "vitest";

import { isShellLanguage, MAX_SHELL_INPUT, tokenizeShell } from "./tokenize";

/** `role:text` for every token except pure whitespace. */
function seq(src: string, language = "bash"): string[] {
  return tokenizeShell(src, language)
    .filter((t) => !(t.role === "text" && t.text.trim() === ""))
    .map((t) => `${t.role}:${t.text}`);
}

describe("tokenizeShell: simple commands", () => {
  it("ls -la /var/log", () => {
    expect(seq("ls -la /var/log")).toEqual(["command:ls", "option:-la", "path:/var/log"]);
  });

  it("a wrapper's own option value is an argument and the program after it is a command", () => {
    expect(seq("sudo -u www-data systemctl restart nginx")).toEqual([
      "command:sudo",
      "option:-u",
      "argument:www-data",
      "command:systemctl",
      "subcommand:restart",
      "argument:nginx",
    ]);
  });

  it('git commit -m "fix: typo" --amend', () => {
    expect(seq('git commit -m "fix: typo" --amend')).toEqual([
      "command:git",
      "subcommand:commit",
      "option:-m",
      'string:"fix: typo"',
      "option:--amend",
    ]);
  });

  it("docker run with a quoted variable glued to a path", () => {
    expect(seq('docker run --rm -p 8080:80 -v "$PWD":/app nginx:alpine')).toEqual([
      "command:docker",
      "subcommand:run",
      "option:--rm",
      "option:-p",
      "argument:8080:80",
      "option:-v",
      'string:"',
      "variable:$PWD",
      'string:"',
      "argument::/app",
      "argument:nginx:alpine",
    ]);
  });

  it("curl keeps a URL fragment as part of the argument", () => {
    expect(seq('curl -sS -H "Authorization: Bearer $TOKEN" https://api.example.com/v1?q=a#frag')).toEqual([
      "command:curl",
      "option:-sS",
      "option:-H",
      'string:"Authorization: Bearer ',
      "variable:$TOKEN",
      'string:"',
      "argument:https://api.example.com/v1?q=a#frag",
    ]);
  });

  it("find -exec starts a command and \\; is an operator", () => {
    expect(seq('find / -name "*.log" -exec rm {} \\;')).toEqual([
      "command:find",
      "path:/",
      "option:-name",
      'string:"*.log"',
      "option:-exec",
      "command:rm",
      "argument:{}",
      "operator:\\;",
    ]);
  });

  it("nmap with a redirect and a pipe", () => {
    expect(seq("nmap -sS -p 1-1000 10.0.0.1 2>/dev/null | grep open")).toEqual([
      "command:nmap",
      "option:-sS",
      "option:-p",
      "argument:1-1000",
      "argument:10.0.0.1",
      "operator:2>",
      "path:/dev/null",
      "operator:|",
      "command:grep",
      "argument:open",
    ]);
  });

  it("iptables has no subcommand", () => {
    expect(seq("iptables -A INPUT -p tcp --dport 22 -j ACCEPT")).toEqual([
      "command:iptables",
      "option:-A",
      "argument:INPUT",
      "option:-p",
      "argument:tcp",
      "option:--dport",
      "argument:22",
      "option:-j",
      "argument:ACCEPT",
    ]);
  });

  it("&& and || start a new command", () => {
    expect(seq('echo "$HOME" && cd ~/projects || exit 1')).toEqual([
      "command:echo",
      'string:"',
      "variable:$HOME",
      'string:"',
      "operator:&&",
      "command:cd",
      "path:~/projects",
      "operator:||",
      "command:exit",
      "argument:1",
    ]);
  });

  it("an assignment before a command names a variable", () => {
    expect(seq("FOO=bar env | grep FOO")).toEqual([
      "variable:FOO",
      "operator:=",
      "argument:bar",
      "command:env",
      "operator:|",
      "command:grep",
      "argument:FOO",
    ]);
  });

  it("a comment starts only where # starts a word", () => {
    expect(seq("chmod 754 script.sh # owner rwx")).toEqual([
      "command:chmod",
      "argument:754",
      "argument:script.sh",
      "comment:# owner rwx",
    ]);
    expect(seq("echo ${#x} a#b")).toEqual(["command:echo", "variable:${#x}", "argument:a#b"]);
  });

  it("a shebang is a comment", () => {
    expect(seq("#!/bin/bash\nls")).toEqual(["comment:#!/bin/bash", "command:ls"]);
  });
});

describe("tokenizeShell: heredocs, loops, continuations", () => {
  it("a heredoc body is one string", () => {
    expect(seq("cat <<EOF > note.txt\nhello $USER\nEOF\nls")).toEqual([
      "command:cat",
      "operator:<<",
      "string:EOF",
      "operator:>",
      "argument:note.txt",
      "string:hello $USER\nEOF\n",
      "command:ls",
    ]);
  });

  it("an unterminated heredoc runs to the end", () => {
    expect(seq("cat <<'X'\nbody\nmore")).toEqual(["command:cat", "operator:<<", "string:'X'", "string:body\nmore"]);
  });

  it("for / do / done are keywords", () => {
    expect(seq('for f in *.txt; do wc -l "$f"; done')).toEqual([
      "keyword:for",
      "variable:f",
      "keyword:in",
      "argument:*.txt",
      "operator:;",
      "keyword:do",
      "command:wc",
      "option:-l",
      'string:"',
      "variable:$f",
      'string:"',
      "operator:;",
      "keyword:done",
    ]);
  });

  it("if / then / fi", () => {
    expect(seq("if grep -q x f; then echo yes; fi")).toEqual([
      "keyword:if",
      "command:grep",
      "option:-q",
      "argument:x",
      "argument:f",
      "operator:;",
      "keyword:then",
      "command:echo",
      "argument:yes",
      "operator:;",
      "keyword:fi",
    ]);
  });

  it("a backslash continuation keeps the command going", () => {
    expect(seq("docker run \\\n  --rm \\\n  -p 80:80 nginx")).toEqual([
      "command:docker",
      "subcommand:run",
      "operator:\\",
      "option:--rm",
      "operator:\\",
      "option:-p",
      "argument:80:80",
      "argument:nginx",
    ]);
  });

  it("command substitution starts a command", () => {
    expect(seq("echo $(date +%F) `whoami`")).toEqual([
      "command:echo",
      "operator:$(",
      "command:date",
      "argument:+%F",
      "operator:)",
      "operator:`",
      "command:whoami",
      "operator:`",
    ]);
  });

  it("variables: $?, ${…}, $1, export assignments", () => {
    expect(seq("echo $? ${HOME:-/x} $1 && export A=b")).toEqual([
      "command:echo",
      "variable:$?",
      "variable:${HOME:-/x}",
      "variable:$1",
      "operator:&&",
      "command:export",
      "variable:A",
      "operator:=",
      "argument:b",
    ]);
  });

  it("an option with =value splits the value off", () => {
    expect(seq("ls --color=auto --sort=/tmp")).toEqual([
      "command:ls",
      "option:--color=",
      "argument:auto",
      "option:--sort=",
      "path:/tmp",
    ]);
  });

  it("an unterminated quote runs to the end of the line, then recovers", () => {
    expect(seq("echo 'abc\nls")).toEqual(["command:echo", "string:'abc", "command:ls"]);
  });
});

describe("tokenizeShell: sessions", () => {
  it("a console session separates prompts, commands and output", () => {
    expect(seq("$ ls -la\ntotal 8\ndrwxr-xr-x 2 u u 4096 .\n$ cat note.txt\nhello", "console")).toEqual([
      "prompt:$",
      "command:ls",
      "option:-la",
      "output:total 8",
      "output:drwxr-xr-x 2 u u 4096 .",
      "prompt:$",
      "command:cat",
      "argument:note.txt",
      "output:hello",
    ]);
  });

  it("# is a prompt only in console, never in bash", () => {
    expect(seq("# id\nuid=0(root)", "console")).toEqual(["prompt:#", "command:id", "output:uid=0(root)"]);
    expect(seq("# id", "bash")).toEqual(["comment:# id"]);
  });

  it("bash whose first line starts with '$ ' is read as a session", () => {
    expect(seq("$ whoami\nroot", "bash")).toEqual(["prompt:$", "command:whoami", "output:root"]);
  });

  it("bash with a later '$ ' line stays a script", () => {
    expect(seq("echo a\n$ b", "bash")[0]).toBe("command:echo");
    expect(seq("echo a\ntotal", "bash")).toEqual(["command:echo", "argument:a", "command:total"]);
  });

  it("a continued line in a session is a command, not output", () => {
    expect(seq("$ docker run \\\n  --rm nginx\nstarted", "console")).toEqual([
      "prompt:$",
      "command:docker",
      "subcommand:run",
      "operator:\\",
      "option:--rm",
      "argument:nginx",
      "output:started",
    ]);
  });

  it("user@host prompts count in a console block", () => {
    expect(seq("student@lab:~$ pwd\n/home/student", "console")).toEqual([
      "prompt:student@lab:~$",
      "command:pwd",
      "output:/home/student",
    ]);
  });

  it("CRLF line endings are kept", () => {
    const text = "ls -la\r\npwd\r\n";
    expect(
      tokenizeShell(text, "bash")
        .map((t) => t.text)
        .join(""),
    ).toBe(text);
    expect(seq(text)).toEqual(["command:ls", "option:-la", "command:pwd"]);
  });
});

describe("tokenizeShell: PowerShell", () => {
  it("a pipeline with a script block", () => {
    expect(seq("Get-Process | Where-Object { $_.CPU -gt 100 } | Select-Object -First 5", "powershell")).toEqual([
      "command:Get-Process",
      "operator:|",
      "command:Where-Object",
      "operator:{",
      "variable:$_.CPU",
      "operator:-gt",
      "argument:100",
      "operator:}",
      "operator:|",
      "command:Select-Object",
      "option:-First",
      "argument:5",
    ]);
  });

  it("strings, parameters, paths and comments", () => {
    expect(seq("Copy-Item -Path 'C:\\a b\\x.txt' -Destination .\\out # copy", "ps1")).toEqual([
      "command:Copy-Item",
      "option:-Path",
      "string:'C:\\a b\\x.txt'",
      "option:-Destination",
      "path:.\\out",
      "comment:# copy",
    ]);
  });

  it("a PS prompt makes a session", () => {
    expect(seq("PS C:\\> Get-Date\nMonday", "powershell")).toEqual([
      "prompt:PS C:\\>",
      "command:Get-Date",
      "output:Monday",
    ]);
    expect(seq("PS C:\\> Get-Date\nMonday", "console")).toEqual([
      "prompt:PS C:\\>",
      "command:Get-Date",
      "output:Monday",
    ]);
  });

  it("variables inside double quotes and a backtick continuation", () => {
    expect(seq('Write-Host "Hi $name" `\n  -NoNewline', "pwsh")).toEqual([
      "command:Write-Host",
      'string:"Hi ',
      "variable:$name",
      'string:"',
      "operator:`",
      "option:-NoNewline",
    ]);
  });

  it("a here-string is one string", () => {
    expect(seq('$x = @"\nline\n"@\nls', "powershell")).toEqual([
      "variable:$x",
      "operator:=",
      'string:@"',
      'string:line\n"@\n',
      "command:ls",
    ]);
  });
});

describe("tokenizeShell: strings and comments across lines", () => {
  it("a single-quoted JSON body spans lines", () => {
    const src =
      'curl -X POST https://x.test/api \\\n  -d \'{"a": 1,\n       "b": 2}\' \\\n  -H "Content-Type: application/json"';
    expect(seq(src)).toEqual([
      "command:curl",
      "option:-X",
      "argument:POST",
      "argument:https://x.test/api",
      "operator:\\",
      "option:-d",
      'string:\'{"a": 1,\n       "b": 2}\'',
      "operator:\\",
      "option:-H",
      'string:"Content-Type: application/json"',
    ]);
  });

  it("a double-quoted commit message spans lines and keeps its variables", () => {
    expect(seq('git commit -m "title\nbody $USER"\nls')).toEqual([
      "command:git",
      "subcommand:commit",
      "option:-m",
      'string:"title\nbody ',
      "variable:$USER",
      'string:"',
      "command:ls",
    ]);
  });

  it("a multi-line string inside a console session does not turn its lines into output", () => {
    expect(seq('$ git commit -m "a\nb"\ndone', "console")).toEqual([
      "prompt:$",
      "command:git",
      "subcommand:commit",
      "option:-m",
      'string:"a\nb"',
      "output:done",
    ]);
  });

  it("a PowerShell block comment spans lines", () => {
    expect(seq("<#\n  notes\n#>\nGet-Date", "powershell")).toEqual(["comment:<#\n  notes\n#>", "command:Get-Date"]);
    expect(seq("<# open\nGet-Date", "powershell")).toEqual(["comment:<# open", "command:Get-Date"]);
  });

  it("an unterminated quote is cut at its line and the next lines are still commands", () => {
    expect(seq('echo "oops\nls -la\ncd /tmp')).toEqual([
      "command:echo",
      'string:"oops',
      "command:ls",
      "option:-la",
      "command:cd",
      "path:/tmp",
    ]);
    expect(seq("echo 'oops\ngit status")[1]).toBe("string:'oops");
  });

  it("a heredoc started on the line where a string ends still reads its body", () => {
    expect(seq('cat <<EOF "a\nb"\nbody\nEOF\nls')).toEqual([
      "command:cat",
      "operator:<<",
      "string:EOF",
      'string:"a\nb"',
      "string:body\nEOF\n",
      "command:ls",
    ]);
  });
});

describe("tokenizeShell: limits", () => {
  it("never throws and returns plain text for an unknown language or too much input", () => {
    expect(tokenizeShell("print(1)", "python")).toEqual([{ role: "text", text: "print(1)" }]);
    const big = "a".repeat(MAX_SHELL_INPUT + 1);
    expect(tokenizeShell(big, "bash")).toEqual([{ role: "text", text: big }]);
    expect(tokenizeShell("", "bash")).toEqual([]);
  });

  it("knows its languages", () => {
    for (const l of ["bash", "sh", "shell", "zsh", "console", "shell-session", "powershell", "ps1", "pwsh", "BASH"]) {
      expect(isShellLanguage(l)).toBe(true);
    }
    expect(isShellLanguage("python")).toBe(false);
    expect(isShellLanguage("constructor")).toBe(false);
  });
});
