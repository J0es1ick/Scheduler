import algebra from "../sections/hero/gallery/art/algebra.webp";
import chemistry from "../sections/hero/gallery/art/chemistry.webp";
import code from "../sections/hero/gallery/art/code.webp";
import design from "../sections/hero/gallery/art/design.webp";
import physics from "../sections/hero/gallery/art/physics.webp";

export const posters = { algebra, chemistry, code, design, physics };
export type SculptureKind = keyof typeof posters;
