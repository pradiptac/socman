import { z } from "zod";

const number = (value: string) => (value === "" ? null : Number(value));

export const floor = z
  .string()
  .trim()
  .regex(/^(-?\d+)?$/, "Enter a whole number. 0 is the ground floor.")
  .transform(number)
  .refine((n) => n === null || (n >= -10 && n <= 200), "Choose a floor from -10 to 200.");

export const area = z
  .string()
  .trim()
  .regex(/^(\d+(\.\d{1,2})?)?$/, "Enter an area such as 82.5.")
  .transform(number)
  .refine((n) => n === null || (n >= 0.01 && n <= 1e6), "Enter an area above zero.");
