import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const requireFromWeb = createRequire(path.join(root, "apps/web/package.json"));
const ts = requireFromWeb("typescript");

const errors = [];
const skippedDirs = new Set(["node_modules", ".git", "build", "dist", "coverage", ".react-router", "generated"]);
const tsExtensions = new Set([".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"]);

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

function scriptKind(fileName) {
  const ext = path.extname(fileName);
  if (ext === ".tsx") {
    return ts.ScriptKind.TSX;
  }
  if (ext === ".ts") {
    return ts.ScriptKind.TS;
  }
  if (ext === ".jsx") {
    return ts.ScriptKind.JSX;
  }
  return ts.ScriptKind.JS;
}

function collectTsComments(text, fileName) {
  const sourceFile = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, scriptKind(fileName));
  const ranges = new Map();
  const add = (list) => {
    if (list) {
      for (const range of list) {
        ranges.set(range.pos, range);
      }
    }
  };
  const visit = (node) => {
    add(ts.getLeadingCommentRanges(text, node.getFullStart()));
    add(ts.getTrailingCommentRanges(text, node.getEnd()));
    for (const child of node.getChildren(sourceFile)) {
      visit(child);
    }
  };
  visit(sourceFile);
  return { sourceFile, ranges: [...ranges.values()].sort((a, b) => a.pos - b.pos) };
}

function allowedTsComment(raw) {
  const trimmed = raw.trim();
  if (trimmed.startsWith("#!")) {
    return true;
  }
  if (trimmed.startsWith("///")) {
    return /^<reference\b/.test(trimmed.slice(3).trim());
  }
  let body;
  if (trimmed.startsWith("//")) {
    body = trimmed.slice(2).trim();
  } else if (trimmed.startsWith("/*")) {
    body = trimmed.slice(2, -2).trim();
  } else {
    return false;
  }
  return (
    /^@ts-(check|ignore|expect-error|nocheck)\b/.test(body) ||
    /^(?:oxlint|eslint)-disable(?:-next-line|-line)?\b/.test(body) ||
    /^@vitest-environment\b/.test(body) ||
    /^c8 ignore\b/.test(body)
  );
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

for (const dir of ["apps/web/app", "apps/web/test"]) {
  walk(
    dir,
    (rel) => tsExtensions.has(path.extname(rel)),
    (full, rel) => {
      const text = fs.readFileSync(full, "utf8");
      const { sourceFile, ranges } = collectTsComments(text, full);
      for (const range of ranges) {
        const raw = text.slice(range.pos, range.end);
        if (allowedTsComment(raw)) {
          continue;
        }
        const { line, character } = sourceFile.getLineAndCharacterOfPosition(range.pos);
        errors.push(`${rel}:${line + 1}:${character + 1}: comment is not allowed: ${JSON.stringify(raw.trim())}`);
      }
    },
  );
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
    `comments are not allowed in web/SQL/CSS sources (keep only directives or generated markers):\n${errors.sort().join("\n")}\n`,
  );
  process.exitCode = 1;
} else {
  process.stdout.write("comments.check.web: ok\n");
}
