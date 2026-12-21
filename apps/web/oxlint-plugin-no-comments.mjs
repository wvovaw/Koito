function isAllowedComment(raw) {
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

export default {
  meta: { name: "koito" },
  rules: {
    "no-comments": {
      meta: {
        type: "problem",
        docs: { description: "Disallow comments except tool and framework directives" },
      },
      create(context) {
        return {
          Program() {
            for (const comment of context.sourceCode.getAllComments()) {
              const raw = context.sourceCode.getText(comment);
              if (!isAllowedComment(raw)) {
                context.report({
                  loc: comment.loc,
                  message: `comment is not allowed: ${JSON.stringify(raw.trim())}`,
                });
              }
            }
          },
        };
      },
    },
  },
};
