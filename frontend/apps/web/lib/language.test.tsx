import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";

import { fill, t, tx } from "./language";

it("puts values where the text names them", () => {
  expect(t("{name} is invited.", { name: "Asha {name}" })).toBe("Asha {name} is invited.");
  expect(fill("{b}, {a}", { a: 0, b: false })).toBe(", 0");
  expect(fill("{unknown}", {})).toBe("{unknown}");
});

it("puts elements into a sentence", () => {
  const sentence = tx(
    "Open <1>bill {number}</1> of {name}.",
    { number: 12, name: "<b>" },
    { 1: (inner) => <b>{inner}</b> },
  );
  expect(renderToStaticMarkup(sentence)).toBe("Open <b>bill 12</b> of &lt;b&gt;.");
});
