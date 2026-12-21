import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

const errors = [];
const skippedDirs = new Set(["node_modules", ".git", "build", "dist", "coverage", ".react-router", "generated"]);

function walk(relDir, predicate, visit) {
  const absDir = path.join(root, relDir);
  if (!fs.existsSync(absDir)) {
    return;
  }
  const stack = [absDir];
  while (stack.length > 0) {
    const dir = stack.pop();
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      const rel = path.relative(root, full).split(path.sep).join("/");
      if (entry.isDirectory()) {
        if (skippedDirs.has(entry.name) || rel === "apps/web/app/shared/api/generated") {
          continue;
        }
        stack.push(full);
        continue;
      }
      if (entry.isFile() && predicate(rel)) {
        visit(full, rel);
      }
    }
  }
}

function lineCol(text, pos) {
  let line = 1;
  let col = 1;
  for (let i = 0; i < pos; i++) {
    if (text[i] === "\n") {
      line++;
      col = 1;
    } else {
      col++;
    }
  }
  return { line, col };
}

function scanCss(text) {
  const comments = [];
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (ch === '"' || ch === "'") {
      const quote = ch;
      i++;
      while (i < text.length) {
        if (text[i] === "\\") {
          i += 2;
          continue;
        }
        if (text[i] === quote) {
          i++;
          break;
        }
        i++;
      }
      continue;
    }
    if (ch === "/" && text[i + 1] === "*") {
      const start = i;
      i += 2;
      while (i < text.length && !(text[i] === "*" && text[i + 1] === "/")) {
        i++;
      }
      if (i < text.length) {
        i += 2;
      }
      comments.push({ pos: start, raw: text.slice(start, i) });
      continue;
    }
    i++;
  }
  return comments;
}

function scanSql(text) {
  const comments = [];
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (ch === "'" || ch === '"' || ch === "`") {
      const quote = ch;
      i++;
      while (i < text.length) {
        if (text[i] === quote) {
          if (text[i + 1] === quote) {
            i += 2;
            continue;
          }
          i++;
          break;
        }
        i++;
      }
      continue;
    }
    if (ch === "[") {
      i++;
      while (i < text.length && text[i] !== "]") {
        i++;
      }
      if (i < text.length) {
        i++;
      }
      continue;
    }
    if (ch === "-" && text[i + 1] === "-") {
      const start = i;
      i += 2;
      while (i < text.length && text[i] !== "\n") {
        i++;
      }
      comments.push({ pos: start, raw: text.slice(start, i) });
      continue;
    }
    if (ch === "/" && text[i + 1] === "*") {
      const start = i;
      i += 2;
      while (i < text.length && !(text[i] === "*" && text[i + 1] === "/")) {
        i++;
      }
      if (i < text.length) {
        i += 2;
      }
      comments.push({ pos: start, raw: text.slice(start, i) });
      continue;
    }
    i++;
  }
  return comments;
}

function allowedSqlComment(raw) {
  return /^--\s*\+goose\b/.test(raw.trim());
}

function report(rel, text, pos, raw) {
  const { line, col } = lineCol(text, pos);
  errors.push(`${rel}:${line}:${col}: comment is not allowed: ${JSON.stringify(raw.trim())}`);
}

for (const dir of ["apps/web/app", "apps/web/test", "apps/docs/src"]) {
  walk(
    dir,
    (rel) => rel.endsWith(".css"),
    (full, rel) => {
      const text = fs.readFileSync(full, "utf8");
      for (const comment of scanCss(text)) {
        report(rel, text, comment.pos, comment.raw);
      }
    },
  );
}

walk(
  "db/migrations_sqlite",
  (rel) => rel.endsWith(".sql"),
  (full, rel) => {
    const text = fs.readFileSync(full, "utf8");
    for (const comment of scanSql(text)) {
      if (!allowedSqlComment(comment.raw)) {
        report(rel, text, comment.pos, comment.raw);
      }
    }
  },
);

if (errors.length > 0) {
  process.stderr.write(
    `comments are not allowed in CSS/SQL sources (keep only goose directives):\n${errors.sort().join("\n")}\n`,
  );
  process.exitCode = 1;
} else {
  process.stdout.write("comments.check.web: css/sql ok\n");
}
