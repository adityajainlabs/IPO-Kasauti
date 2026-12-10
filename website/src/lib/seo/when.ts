// Month and year of this build (IST), for page titles. The site is rebuilt to stay current.
export const monthYear = () => new Date().toLocaleDateString('en-IN', { month: 'long', year: 'numeric', timeZone: 'Asia/Kolkata' });
export const year = () => new Date().toLocaleDateString('en-IN', { year: 'numeric', timeZone: 'Asia/Kolkata' });
