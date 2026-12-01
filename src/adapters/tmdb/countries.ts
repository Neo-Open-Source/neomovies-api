const COUNTRIES: Record<string, string> = {
  US: 'США',
  GB: 'Великобритания',
  CA: 'Канада',
  AU: 'Австралия',
  NZ: 'Новая Зеландия',
  FR: 'Франция',
  DE: 'Германия',
  ES: 'Испания',
  IT: 'Италия',
  PT: 'Португалия',
  NL: 'Нидерланды',
  BE: 'Бельгия',
  CH: 'Швейцария',
  AT: 'Австрия',
  SE: 'Швеция',
  NO: 'Норвегия',
  DK: 'Дания',
  FI: 'Финляндия',
  PL: 'Польша',
  CZ: 'Чехия',
  IE: 'Ирландия',
  IS: 'Исландия',
  GR: 'Греция',
  MX: 'Мексика',
  BR: 'Бразилия',
  AR: 'Аргентина',
};

export function countryNames(codes: readonly string[]): string[] {
  return [
    ...new Set(
      codes.flatMap((code) => {
        const name = COUNTRIES[code];
        return name === undefined ? [] : [name];
      }),
    ),
  ].sort();
}
