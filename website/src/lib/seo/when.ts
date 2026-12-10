// Month and year of this build (IST), for page titles. The site is rebuilt to stay current.
export const monthYear = () => new Date().toLocaleDateString('en-IN', { month: 'long', year: 'numeric', timeZone: 'Asia/Kolkata' });
export const year = () => new Date().toLocaleDateString('en-IN', { year: 'numeric', timeZone: 'Asia/Kolkata' });
const MONTHS_HI = ['जनवरी', 'फ़रवरी', 'मार्च', 'अप्रैल', 'मई', 'जून', 'जुलाई', 'अगस्त', 'सितंबर', 'अक्टूबर', 'नवंबर', 'दिसंबर'];
/** "दिसंबर 2026" (IST). */
export const monthYearHi = () => {
  const [m, y] = new Date().toLocaleDateString('en-GB', { month: 'numeric', year: 'numeric', timeZone: 'Asia/Kolkata' }).split('/');
  return `${MONTHS_HI[Number(m) - 1]} ${y}`;
};
