// yiz-ai: fills in what the author would only repeat, so that a file holds the
// facts of the diagram and nothing else. What the file does say always wins.
const VERSION = { workflow: 2, lifecycle: 3 };
const isObject = value => value !== null && typeof value === 'object' && !Array.isArray(value);

export function withDefaults(type, diagram) {
  if (!isObject(diagram)) return diagram;
  diagram.schema_version ??= VERSION[type] ?? 1;
  diagram.diagram_type ??= type;
  if (isObject(diagram.meta)) {
    diagram.meta.output ??= `${type}.html`;
    diagram.meta.locale ??= 'es';
    diagram.meta.quality_profile ??= 'showcase';
    delete diagram.meta.visual_preset; // there is one single style
  }
  const placed = { architecture: ['components', 'pos', 'row'], workflow: ['nodes', 'col'] }[type];
  if (placed && !diagram.layout && Array.isArray(diagram[placed[0]])
    && !diagram[placed[0]].some(item => placed.slice(1).some(key => item?.[key] !== undefined))) diagram.layout = { mode: 'auto' };
  if (type === 'sequence') spaceMessages(diagram);
  return diagram;
}

// Messages run in the order in which they were written. A segment or an
// activation may name the message where it starts and the one where it ends.
const FIRST = 160;
const STEP = 36;

function spaceMessages(diagram) {
  if (!Array.isArray(diagram.messages)) return;
  if (diagram.messages.every(message => isObject(message) && message.y === undefined)) {
    diagram.messages.forEach((message, index) => { message.y = FIRST + index * STEP; });
  }
  const at = new Map(diagram.messages.filter(message => message?.id).map(message => [message.id, message.y]));
  for (const [list, room] of [[diagram.segments, 12], [diagram.activations, 4]]) {
    if (!Array.isArray(list)) continue;
    for (const item of list) {
      if (at.has(item?.from)) item.from = at.get(item.from) - room;
      if (at.has(item?.to)) item.to = at.get(item.to) + room;
    }
  }
}
