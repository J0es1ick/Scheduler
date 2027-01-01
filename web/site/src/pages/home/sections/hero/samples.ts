import { translate } from "../../../../i18n";

export const days = [translate("Понедельник"), translate("Вторник"), translate("Среда"), translate("Четверг"), translate("Пятница")];
export const slots = [
  ["08:00", "09:30", translate("Лекция")],
  ["09:50", "11:20", translate("Практика")],
  ["12:10", "13:40", translate("Лабораторная")],
];
export const student = [
  [translate("Высшая математика"), translate("А-203"), translate("Павлова Е. А.")],
  [translate("Иностранный язык"), translate("Б-401"), translate("Смирнов А. В.")],
  [translate("Программирование"), translate("А-312"), translate("Орлова Н. В.")],
  [translate("Физика"), translate("В-204"), translate("Соколов А. П.")],
  [translate("Информатика"), translate("Б-110"), translate("Орлова Н. В.")],
  [translate("Химия"), translate("Б-110"), translate("Климова И. С.")],
  [translate("Инженерная графика"), translate("Б-401"), translate("Смирнов А. В.")],
];
export const teacher = [
  [translate("Высшая математика"), translate("А-203"), translate("ИВТ-21, ИВТ-22")],
  [translate("Математический анализ"), translate("А-102"), translate("ПИ-11")],
  [translate("Теория вероятностей"), translate("Б-315"), translate("ИВТ-31")],
  [translate("Линейная алгебра"), translate("Б-201"), translate("ПИ-21")],
  [translate("Дискретная математика"), translate("А-210"), translate("ИВТ-22")],
];
