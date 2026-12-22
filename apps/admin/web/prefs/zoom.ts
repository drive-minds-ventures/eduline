/** "Everything bigger" (css/look.css): the page's zoom. What the browser measures is in screen pixels, what we set as
 *  left or top is before the zoom, so a measured place is divided by this. */
export const pageZoom = () => (typeof document === 'undefined' ? 1 : Number(document.documentElement.style.getPropertyValue('--zoom')) || 1);
