export type CollectionTheme = {
  key: string;
  keywordId: number;
  titles: { ru: string; uk: string; en: string };
  descriptions: { ru: string; uk: string; en: string };
};

export const THEMES: readonly CollectionTheme[] = [
  {
    key: 'christmas',
    keywordId: 207317,
    titles: {
      ru: 'Новогодние фильмы',
      uk: 'Новорічні фільми',
      en: 'Christmas movies',
    },
    descriptions: {
      ru: 'Фильмы про Новый год, зимние праздники и рождественское настроение.',
      uk: 'Фільми про Новий рік, зимові свята та різдвяний настрій.',
      en: 'Movies about New Year, winter holidays and the Christmas spirit.',
    },
  },
  {
    key: 'autumn',
    keywordId: 178883,
    titles: {
      ru: 'Осенние фильмы',
      uk: 'Осінні фільми',
      en: 'Autumn movies',
    },
    descriptions: {
      ru: 'Истории с осенней атмосферой, яркой листвой и дождливыми городами.',
      uk: 'Історії з осінньою атмосферою, яскравим листям і дощовими містами.',
      en: 'Stories with an autumn mood, bright leaves and rainy cities.',
    },
  },
  {
    key: 'halloween',
    keywordId: 3335,
    titles: {
      ru: 'Фильмы на Хэллоуин',
      uk: 'Фільми на Гелловін',
      en: 'Halloween movies',
    },
    descriptions: {
      ru: 'Ужасы, мистика и чёрный юмор для вечеринки в честь Хэллоуина.',
      uk: 'Жахи, містика та чорний гумор для вечірки на Гелловін.',
      en: 'Horror, mystery and dark humour for a Halloween night.',
    },
  },
  {
    key: 'summer',
    keywordId: 13088,
    titles: {
      ru: 'Летние фильмы',
      uk: 'Літні фільми',
      en: 'Summer movies',
    },
    descriptions: {
      ru: 'Лёгкие истории о каникулах, поездках и долгих тёплых днях.',
      uk: 'Легкі історії про канікули, подорожі та довгі теплі дні.',
      en: 'Light stories about holidays, road trips and long warm days.',
    },
  },
];
