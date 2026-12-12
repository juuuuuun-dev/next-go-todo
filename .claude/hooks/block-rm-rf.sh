#!/bin/bash
# PreToolUse(Bash) hook: rm に再帰(-r/-R/--recursive)と強制(-f/--force)が両方付いたコマンドをブロックする
cmd=$(jq -r '.tool_input.command // empty')
[ -z "$cmd" ] && exit 0

if printf '%s' "$cmd" | perl -0777 -ne '
  while (/(?:^|[\s;&|(`\/])rm\s+([^;&|)`\n]*)/g) {
    my $a = " $1 ";
    my $r = ($a =~ /\s-[a-zA-Z]*[rR][a-zA-Z]*\s/ || $a =~ /\s--recursive\s/);
    my $f = ($a =~ /\s-[a-zA-Z]*f[a-zA-Z]*\s/   || $a =~ /\s--force\s/);
    if ($r && $f) { exit 0 }
  }
  exit 1'; then
  echo "ブロック: rm -rf（再帰+強制削除）はフックで禁止されています。削除が必要ならユーザーに確認してください。" >&2
  exit 2
fi
exit 0
