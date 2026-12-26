import { z } from "zod";
import { say } from "@/lib/language";

const number = (value: string) => (value === "" ? null : Number(value));

export const floor = z
  .string()
  .trim()
  .regex(/^(-?\d+)?$/, say("Enter a whole number. 0 is the ground floor."))
  .transform(number)
  .refine((n) => n === null || (n >= -10 && n <= 200), say("Choose a floor from -10 to 200."));

export const area = z
  .string()
  .trim()
  .regex(/^(\d+(\.\d{1,2})?)?$/, say("Enter an area such as 82.5."))
  .transform(number)
  .refine((n) => n === null || (n >= 0.01 && n <= 1e6), say("Enter an area above zero."));
