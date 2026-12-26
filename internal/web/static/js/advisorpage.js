// /advisor: a page to link to. The router opens the advisor full-page over it
// (app.js); this view is what is left once the visitor closes that panel.
export function renderAdvisor(el) {
  el.innerHTML = `<section class="k-empty">
    <h1>找包顧問</h1>
    <p>跟顧問說預算、用途或喜歡的牌子，他會從 Kura 目前的在售商品裡挑幾件，說明價格和行情差多少、要注意什麼。</p>
    <div class="k-advpage__acts">
      <button type="button" class="k-hero__ask" data-adv-full><span class="k-adv__seal" aria-hidden="true">蔵</span>開啟顧問</button>
      <a class="k-link" href="/browse">先看看價格最美</a>
    </div>
  </section>`;
}
