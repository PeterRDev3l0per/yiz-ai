// yiz-ai: without logos of other companies nothing has to be downloaded, so
// this file no longer opens connections. It keeps the names that others import.
import { throwDiagnosticError } from './diagnostics.mjs';
import { textUnits } from './utils.mjs';
import {
  BRAND_COLLECTIONS as COLLECTIONS,
  measureBrandTopRailProblem as measureBrandTopRailProblemCore,
} from './brand-marks-lookup.mjs';

export {
  brandLabelFitWidth, brandMarkFor, brandMetadataFor, cloneDiagramWithBrandMarks, renderBrandMark,
} from './brand-marks-lookup.mjs';

export async function prepareDiagramBrandMarks(diagramType, diagram) {
  const collection = COLLECTIONS[diagramType];
  const nodes = collection && Array.isArray(diagram[collection]) ? diagram[collection] : [];
  const found = nodes.flatMap((node, index) => node?.brand ? [`/${collection}/${index}/brand`] : []);
  if (!found.length) return;
  throwDiagnosticError(`Logos of other companies are not supported: ${found.join(', ')}`, found.map(where => ({
    code: 'brand/unsupported', severity: 'error', message: `${where} is not supported`,
    subject: { diagramType, collection }, evidence: {},
    supportedFixes: [`remove ${where}; the label and the type already say what it is`],
  })));
}

export function measureBrandTopRailProblem(node, width, minimumFontSize, subject = 'Node') {
  return measureBrandTopRailProblemCore(node, width, minimumFontSize, subject, textUnits);
}

export function brandTopRailProblem(node, width, minimumFontSize, subject) {
  return measureBrandTopRailProblem(node, width, minimumFontSize, subject)?.message ?? null;
}
