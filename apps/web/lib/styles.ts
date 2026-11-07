// Button looks, shared by real buttons and by links drawn as buttons.
export const buttonBase =
  "inline-flex items-center justify-center rounded-full border-2 px-4 py-1.5 text-sm font-extrabold transition-[background-color,box-shadow,translate] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 enabled:active:translate-y-0.5 disabled:cursor-not-allowed disabled:shadow-none";

export const buttonStyles = {
  primary: "border-white bg-brand text-slate-900 shadow-lip hover:bg-brand-hover disabled:bg-brand-soft disabled:text-slate-500",
  secondary: "border-slate-200 bg-white text-slate-700 shadow-lip hover:bg-slate-50 disabled:text-slate-400",
  danger: "border-rose-200 bg-white text-rose-700 shadow-lip hover:bg-rose-50 disabled:text-rose-300",
};

export const eyebrowStyle = "inline-block rounded-full bg-indigo-50 px-3 py-0.5 text-xs font-extrabold text-indigo-700";
