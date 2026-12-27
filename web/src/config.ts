// The one place that reads the build setting. Tests never import this file:
// import.meta.env exists only under Vite.
import { apiBase } from "./lib/api.ts";

export const API_BASE = apiBase(import.meta.env.VITE_API_URL, import.meta.env.PROD);
