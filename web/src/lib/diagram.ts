type Common = {
	/** What the diagram shows, for someone who can't see it. */
	alt: string;
	caption: string;
};

export type Box = {
	x: number;
	y: number;
	w: number;
	h?: number;
	title: string;
	note?: string;
	/** outside is not part of SquirrelBot. store holds data. */
	tone?: 'core' | 'outside' | 'store';
};

export type Arrow = {
	points: [number, number][];
	label?: string;
	/** Where the label's center goes. */
	at?: [number, number];
	both?: boolean;
	dashed?: boolean;
};

export type BoxDiagram = Common & {
	kind: 'boxes';
	height: number;
	groups?: { x: number; y: number; w: number; h: number; title: string }[];
	boxes: Box[];
	arrows: Arrow[];
};

/** from and to are positions in actors. A step from an actor to itself is work it does alone. */
export type Step = { from: number; to: number; text: string; reply?: boolean };

export type SequenceDiagram = Common & {
	kind: 'sequence';
	actors: { title: string; note?: string }[];
	steps: Step[];
};

export type Diagram = BoxDiagram | SequenceDiagram;

/** Every diagram is drawn this wide, then scaled to the page. */
export const diagramWidth = 640;
export const boxHeight = 52;
