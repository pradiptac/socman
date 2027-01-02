import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";

/**
 * Every English text that the code shows by way of `t` and its companions, for comparing with a dictionary.
 * `without` leaves out files, or folders that end in "/".
 */
export function texts(root: string, without: string[] = []): Set<string> {
  const found = new Set<string>();
  const literals = (node: ts.Node) => {
    if (ts.isStringLiteralLike(node)) found.add(node.text);
    else if (ts.isConditionalExpression(node)) [node.whenTrue, node.whenFalse].forEach(literals);
    else if (ts.isParenthesizedExpression(node)) literals(node.expression);
  };
  const read = (file: string) => {
    const kind = file.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
    const source = ts.createSourceFile(file, readFileSync(file, "utf8"), 99, true, kind);
    const visit = (node: ts.Node) => {
      if (ts.isCallExpression(node) && ts.isIdentifier(node.expression)) {
        const [first, second, third] = node.arguments;
        const name = node.expression.text;
        if (/^(t|tx|say|titled)$/.test(name) && first) literals(first);
        if (name === "count" && second && third) [second, third].forEach(literals);
      }
      ts.forEachChild(node, visit);
    };
    visit(source);
  };
  for (const folder of ["app", "components", "features", "lib"]) {
    for (const entry of readdirSync(join(root, folder), { recursive: true, encoding: "utf8" })) {
      const left = without.some((name) =>
        name.endsWith("/") ? `${folder}/${entry}`.startsWith(name) : `${folder}/${entry}` === name,
      );
      if (/\.tsx?$/.test(entry) && !/\.test\.|\.d\.ts$/.test(entry) && !left)
        read(join(root, folder, entry));
    }
  }
  return found;
}
