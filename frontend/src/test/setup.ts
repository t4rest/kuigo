import "@testing-library/jest-dom/vitest";

// jsdom exposes HTMLDialogElement without native modal behavior.
if (!HTMLDialogElement.prototype.showModal) {
  HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  HTMLDialogElement.prototype.close = function () { this.open = false; };
}
