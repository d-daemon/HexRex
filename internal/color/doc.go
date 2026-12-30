// Package color is the math under the theme builder: OKLCH conversions,
// fitting colors to the screen, contrast, and color-blindness simulation.
//
// Published sources, checked December 30, 2026:
//   - sRGB curve: CSS Color 4, https://www.w3.org/TR/css-color-4/
//   - OKLab: Björn Ottosson, https://bottosson.github.io/posts/oklab/
//   - contrast: WCAG 2.2, https://www.w3.org/TR/WCAG22/
//   - color blindness: Machado, Oliveira and Fernandes, severity 1.0,
//     https://www.inf.ufrgs.br/~oliveira/pubs_files/CVD_Simulation/CVD_Simulation.html
//
// Products are written float64(a*b) before they're added. Go may otherwise
// join the two steps on arm64, and round differently than on amd64.
package color
