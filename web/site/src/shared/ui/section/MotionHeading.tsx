import styles from "./MotionHeading.module.css";

type Props = {
  first: string;
  second: string;
  effect: "roll" | "split" | "turn" | "join";
};

export function MotionHeading({ first, second, effect }: Props) {
  return (
    <h2 className={styles[effect]} data-motion-title>
      <span className={styles.line}><span>{first}</span></span>{" "}
      <em className={styles.line}><span>{second}</span></em>
    </h2>
  );
}
