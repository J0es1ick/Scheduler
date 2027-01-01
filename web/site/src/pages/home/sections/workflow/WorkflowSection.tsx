import { translate } from "../../../../i18n";
import { useState } from "react";
import { ArrowUpRight, CheckCheck, RotateCcw, Check } from "lucide-react";
import { SchedulerMark } from "../../../../../../shared/brand/SchedulerMark";
import { classNames } from "../../../../../../shared/classNames";
import sectionStyles from "../../../../shared/ui/section/Section.module.css";
import { MotionHeading } from "../../../../shared/ui/section/MotionHeading";
import { Sculpture } from "../../sculptures/Sculpture";
import styles from "./WorkflowSection.module.css";

export function WorkflowSection({ botURL, universities }: { botURL: string; universities: string[] }) {
  const [answers, setAnswers] = useState<string[]>([]);
  const teacher = answers[0] === translate("Преподаватель");
  const steps = [
    {
      title: translate("Роль"),
      prompt: translate("Привет! Я подскажу, когда и где пройдут пары. Вы учитесь или преподаёте?"),
      options: [translate("Студент"), translate("Преподаватель")],
    },
    {
      title: translate("Университет"),
      prompt: translate("Выберите ваш вуз"),
      options: universities.length ? universities.slice(0, 3) : [translate("Учебный вуз")],
    },
    {
      title: teacher ? translate("Преподаватель") : translate("Группа"),
      prompt: teacher ? translate("Подтвердите ФИО") : translate("Выберите группу"),
      options: teacher ? [translate("Павлова Елена Андреевна")] : [translate("ИВТ-21"), translate("ПИ-22")],
    },
    {
      title: translate("Уведомления"),
      prompt: translate("Во сколько присылать расписание?"),
      options: ["06:00", "07:00", "08:00", translate("Позже")],
    },
  ];
  const current = steps[answers.length];
  const time = answers[3];
  return (
    <section className={classNames(sectionStyles["public-section"], styles.setup)} id="how-it-works" data-scene>
      <Sculpture kind="design" className={styles.fan} cue={answers.length} />
      <div className={classNames(sectionStyles["public-container"], styles.layout)} data-reveal>
        <div>
          <span className={sectionStyles["public-kicker"]}>{translate("Как это работает")}</span>
          <MotionHeading first={translate("Первый диалог")} second={translate("с ботом")} effect="roll" />
          <p>{translate("Выберите вуз, найдите свою группу или фамилию и укажите время для утренней отправки. Попробуйте прямо здесь.")}</p>
          <ol className={styles.steps}>
            {steps.map(({ title }, i) => (
              <li key={i}>
                <button
                  disabled={i > answers.length}
                  aria-current={i === answers.length ? "step" : undefined}
                  onClick={() => setAnswers(answers.slice(0, i))}
                >
                  <span>{i < answers.length ? <Check size={14} /> : "0" + (i + 1)}</span> {title}
                </button>
              </li>
            ))}
          </ol>
        </div>
        <div className={styles.dialog} data-surface-light>
          <header>
            <div className={styles.mark} aria-hidden="true">
              <SchedulerMark size={26} />
            </div>
            <strong>Scheduler</strong>{" " + translate("Пример")}<button onClick={() => setAnswers([])} aria-label={translate("Начать пример заново")}>
              <RotateCcw size={17} />
            </button>
          </header>
          <div className={styles.progress} aria-hidden="true">
            <i style={{ transform: "scaleX(" + answers.length / steps.length + ")" }} />
          </div>
          <div className={styles.chat} aria-live="polite">
            <div className={styles.replies}>
              {answers.map((answer, i) => (
                <button
                  key={answer}
                  onClick={() => setAnswers(answers.slice(0, i))}
                  aria-label={(translate("Изменить ответ") + " ") + answer}
                >
                  {answer}
                  <CheckCheck size={15} />
                </button>
              ))}
            </div>
            <div key={answers.length} className={styles.question}>
              {current?.prompt ??
                (time === translate("Позже")
                  ? translate("Готово! Расписание доступно по запросу.")
                  : (translate("Готово! Буду отправлять расписание каждый день в") + " ") + time + ".")}
            </div>
            <div className={styles.options}>
              {current ? (
                current.options.map((option) => (
                  <button
                    key={option}
                    aria-label={(translate("Выбрать вариант") + " ") + option}
                    onClick={() => setAnswers([...answers, option])}
                  >
                    {option}
                  </button>
                ))
              ) : (
                <a href={botURL} target="_blank" rel="noreferrer">{translate("Перейти в Telegram") + " "}<ArrowUpRight size={17} />
                </a>
              )}
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
