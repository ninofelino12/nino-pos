(function () {
  "use strict";

  function $(sel, root) { return (root || document).querySelector(sel); }
  function $all(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function fmt(n) { return "Rp " + Math.round(Number(n) || 0).toLocaleString("id-ID"); }
  function esc(s) { return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) { return ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]; }); }

  // Sidebar toggle
  var burger = $("#burger");
  if (burger) burger.addEventListener("click", function () { var sb = $("#sidebar"); if (sb) sb.classList.toggle("open"); });

  // Tabs
  $all(".tabs button[data-tab]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var root = btn.closest(".tabbed") || document;
      $all(".tabs button[data-tab]", root).forEach(function (b) { b.classList.remove("active"); });
      $all(".tab-pane", root).forEach(function (p) { p.classList.remove("active"); });
      btn.classList.add("active");
      var pane = $('#' + btn.getAttribute("data-tab"), root);
      if (pane) pane.classList.add("active");
    });
  });

  // Select all + bulk bar
  var checkAll = $("#check-all");
  var rowChecks = $all(".row-check");
  var bulkbar = $("#bulkbar");
  function syncBulk() {
    var checked = rowChecks.filter(function (c) { return c.checked; });
    var countEl = $("#bulk-count");
    if (countEl) countEl.textContent = checked.length;
    if (bulkbar) bulkbar.classList.toggle("show", checked.length > 0);
    if (checkAll) checkAll.checked = rowChecks.length > 0 && checked.length === rowChecks.length;
  }
  if (checkAll) {
    checkAll.addEventListener("change", function () {
      rowChecks.forEach(function (c) { c.checked = checkAll.checked; });
      syncBulk();
    });
  }
  rowChecks.forEach(function (c) { c.addEventListener("change", syncBulk); });

  // Row click opens detail
  $all("tr[data-href]").forEach(function (tr) {
    tr.addEventListener("click", function (e) {
      if (e.target.closest("input, a, button, label, select")) return;
      window.location = tr.getAttribute("data-href");
    });
  });

  // Bulk action submit
  var bulkForm = $("#bulk-form");
  if (bulkForm) {
    $all("[data-bulk-action]", bulkForm).forEach(function (b) {
      b.addEventListener("click", function () {
        var checked = rowChecks.filter(function (c) { return c.checked; }).map(function (c) { return c.value; });
        if (!checked.length) return;
        var action = b.getAttribute("data-bulk-action");
        if (action === "delete" && !confirm("Hapus " + checked.length + " data terpilih?")) return;
        var input = $("#bulk-action-input");
        if (input) input.value = action;
        $all(".row-check").forEach(function (c) {
          var hid = document.createElement("input");
          hid.type = "hidden"; hid.name = "ids"; hid.value = c.value;
          bulkForm.appendChild(hid);
        });
        bulkForm.submit();
      });
    });
  }

  // Column visibility
  $all(".cols-menu").forEach(function (menu) {
    var trigger = $(".cols-trigger", menu);
    if (trigger) trigger.addEventListener("click", function (e) { e.stopPropagation(); menu.classList.toggle("open"); });
    var key = "cols:" + (menu.getAttribute("data-cols-key") || location.pathname);
    var table = menu.closest(".o-list");
    function apply() {
      if (!table) return;
      $all("input[data-col]", menu).forEach(function (cb) {
        var col = cb.getAttribute("data-col");
        $all('tr > [data-col="' + col + '"]', table).forEach(function (el) { el.classList.toggle("hidden-col", !cb.checked); });
      });
    }
    var saved = null;
    try { saved = JSON.parse(localStorage.getItem(key) || "null"); } catch (e) { saved = null; }
    $all("input[data-col]", menu).forEach(function (cb) {
      if (saved && saved[cb.getAttribute("data-col")] === false) cb.checked = false;
      cb.addEventListener("change", apply);
    });
    apply();
    var form = menu.closest("form");
    if (form) form.addEventListener("submit", function () {
      var state = {};
      $all("input[data-col]", menu).forEach(function (cb) { state[cb.getAttribute("data-col")] = cb.checked; });
      try { localStorage.setItem(key, JSON.stringify(state)); } catch (e) {}
    });
  });
  document.addEventListener("click", function () { $all(".cols-menu.open").forEach(function (m) { m.classList.remove("open"); }); });

  // Confirm delete forms
  $all("form[data-confirm]").forEach(function (f) {
    f.addEventListener("submit", function (e) { if (!confirm(f.getAttribute("data-confirm"))) e.preventDefault(); });
  });

  // POS
  var posRoot = $("#pos-root");
  if (posRoot) initPOS(posRoot);

  function initPOS(root) {
    var products = [];
    try { products = JSON.parse($("#pos-products-data").textContent || "[]"); } catch (e) { products = []; }
    if (!products || !products.length) { try { products = JSON.parse(localStorage.getItem("pos_products") || "[]"); } catch (e) { products = []; } }
    if (products && products.length) { try { localStorage.setItem("pos_products", JSON.stringify(products)); } catch (e) {} }
    var taxPercent = Number(root.getAttribute("data-tax") || 0);
    var cart = {};
    var itemsEl = $("#cart-items");
    var searchEl = $("#pos-search");
    var gridEl = $("#pos-grid");
    var cat = "all";
    var connStatus = $("#pos-conn-status");
    var pendingEl = $("#pos-pending");
    var syncBtn = $("#pos-sync");
    var PENDING_KEY = "pos_pending_sales";
    function loadPending() { try { return JSON.parse(localStorage.getItem(PENDING_KEY) || "[]"); } catch (e) { return []; } }
    function savePending(list) { try { localStorage.setItem(PENDING_KEY, JSON.stringify(list || [])); } catch (e) {} }
    var serverOnline = navigator.onLine;
    function updatePendingUI() {
      var list = loadPending();
      if (pendingEl) {
        if (list.length) { pendingEl.style.display = ""; pendingEl.textContent = list.length + " tertunda"; }
        else { pendingEl.style.display = "none"; }
      }
      if (syncBtn) syncBtn.style.display = (list.length && serverOnline) ? "" : "none";
    }
    function setConnStatus(v) {
      serverOnline = !!v;
      if (connStatus) { connStatus.textContent = serverOnline ? "Online" : "Offline"; connStatus.className = "badge " + (serverOnline ? "badge-success" : "badge-danger"); }
      updatePendingUI();
      if (serverOnline) syncPending();
    }
    function ping() {
      if (!navigator.onLine) { setConnStatus(false); return; }
      fetch("/health", { method: "GET", credentials: "same-origin", cache: "no-store" })
        .then(function (r) { setConnStatus(r && r.ok); })
        .catch(function () { setConnStatus(false); });
    }
    function syncPending() {
      if (!serverOnline) return;
      var list = loadPending();
      if (!list.length) { updatePendingUI(); return; }
      var idx = 0;
      function next() {
        if (idx >= list.length) { savePending(list); updatePendingUI(); return; }
        var sale = list[idx];
        var fd = new FormData();
        fd.append("csrf", sale.csrf || "");
        fd.append("items", JSON.stringify(sale.items || []));
        fd.append("discount", sale.discount || 0);
        fd.append("customer_id", sale.customer_id || "");
        fd.append("payment_method", sale.payment_method || "cash");
        fd.append("amount_paid", sale.amount_paid || 0);
        fetch("/pos/checkout", { method: "POST", credentials: "same-origin", body: fd, redirect: "follow" })
          .then(function (r) {
            var ok = r && r.ok && /\/sales\//.test(r.url || "");
            if (ok) { list.splice(idx, 1); }
            else { idx++; }
            next();
          })
          .catch(function () { idx++; next(); });
      }
      next();
    }
    if (syncBtn) syncBtn.addEventListener("click", function () { if (serverOnline) syncPending(); });
    window.addEventListener("online", ping);
    window.addEventListener("offline", function () { setConnStatus(false); });
    setInterval(ping, 15000);

    function add(id) {
      var p = products.filter(function (x) { return x.id === id; })[0];
      if (!p) return;
      var cur = cart[id] ? cart[id].qty : 0;
      if (p.stock >= 0 && cur + 1 > p.stock) { alert("Stok " + p.name + " tidak cukup"); return; }
      cart[id] = { product: p, qty: cur + 1 };
      renderCart();
    }
    function setQty(id, qty) {
      if (!cart[id]) return;
      var p = cart[id].product;
      qty = Math.max(0, Math.floor(qty));
      if (qty === 0) delete cart[id];
      else {
        if (p.stock >= 0 && qty > p.stock) { alert("Stok " + p.name + " tidak cukup"); qty = p.stock; }
        cart[id].qty = qty;
      }
      renderCart();
    }
    function totals() {
      var subtotal = 0;
      Object.keys(cart).forEach(function (k) { subtotal += cart[k].qty * cart[k].product.price; });
      var discount = Math.floor(Number($("#pos-discount").value) || 0);
      if (discount < 0) discount = 0;
      if (discount > subtotal) discount = subtotal;
      var tax = Math.round(((subtotal - discount) * taxPercent) / 100);
      return { subtotal: subtotal, discount: discount, tax: tax, total: subtotal - discount + tax };
    }
    function renderCart() {
      var ids = Object.keys(cart);
      if (!ids.length) {
        itemsEl.innerHTML = '<div class="cart-empty">Belum ada item.<br>Klik produk untuk menambah.</div>';
      } else {
        itemsEl.innerHTML = ids.map(function (id) {
          var it = cart[id], p = it.product;
          return '<div class="cart-item" data-id="' + p.id + '">' +
            '<div><div class="ci-name">' + esc(p.name) + '</div><div class="ci-price">' + fmt(p.price) + '</div></div>' +
            '<div class="ci-total">' + fmt(p.price * it.qty) + '</div>' +
            '<div class="ci-qty"><button type="button" data-act="dec">−</button><span>' + it.qty + '</span><button type="button" data-act="inc">+</button></div>' +
            '<button type="button" class="ci-remove" data-act="rm">Hapus</button>' +
            '</div>';
        }).join("");
      }
      var t = totals();
      $("#pos-subtotal").textContent = fmt(t.subtotal);
      $("#pos-tax").textContent = fmt(t.tax);
      $("#pos-discount-view").textContent = "- " + fmt(t.discount);
      $("#pos-total").textContent = fmt(t.total);
      $("#pos-count").textContent = Object.keys(cart).reduce(function (a, k) { return a + cart[k].qty; }, 0) + " item";
      renderProducts();
    }
    function renderProducts() {
      var q = (searchEl && searchEl.value || "").toLowerCase().trim();
      var list = products.filter(function (p) {
        if (cat !== "all" && String(p.category_id) !== String(cat)) return false;
        if (!q) return true;
        return (p.name + " " + (p.sku || "") + " " + (p.barcode || "")).toLowerCase().indexOf(q) >= 0;
      });
      if (!list.length) { gridEl.innerHTML = '<div class="cart-empty" style="grid-column:1/-1">Produk tidak ditemukan</div>'; return; }
      gridEl.innerHTML = list.map(function (p) {
        var out = p.stock <= 0;
        return '<div class="pos-product' + (out ? " out" : "") + '" data-pid="' + p.id + '">' +
          '<div class="p-name">' + esc(p.name) + '</div>' +
          '<div class="p-sku">' + esc(p.sku || "") + '</div>' +
          '<div class="p-price">' + fmt(p.price) + '</div>' +
          '<div class="p-stock">Stok: ' + p.stock + '</div>' +
          '</div>';
      }).join("");
    }
    gridEl.addEventListener("click", function (e) {
      var card = e.target.closest(".pos-product");
      if (!card || card.classList.contains("out")) return;
      add(Number(card.getAttribute("data-pid")));
    });
    itemsEl.addEventListener("click", function (e) {
      var btn = e.target.closest("button[data-act]");
      if (!btn) return;
      var id = Number(btn.closest(".cart-item").getAttribute("data-id"));
      var act = btn.getAttribute("data-act");
      if (act === "inc") setQty(id, cart[id].qty + 1);
      if (act === "dec") setQty(id, cart[id].qty - 1);
      if (act === "rm") setQty(id, 0);
    });
    if (searchEl) searchEl.addEventListener("input", renderProducts);
    $all(".pos-filters button").forEach(function (b) {
      b.addEventListener("click", function () {
        $all(".pos-filters button").forEach(function (x) { x.classList.remove("active"); });
        b.classList.add("active");
        cat = b.getAttribute("data-cat");
        renderProducts();
      });
    });
    var barcodeEl = $("#pos-barcode");
    if (barcodeEl) barcodeEl.addEventListener("keydown", function (e) {
      if (e.key !== "Enter") return;
      e.preventDefault();
      var code = barcodeEl.value.trim().toLowerCase();
      barcodeEl.value = "";
      if (!code) return;
      var p = products.filter(function (x) { return String(x.barcode || "").toLowerCase() === code || String(x.sku || "").toLowerCase() === code; })[0];
      if (p) add(p.id); else alert("Produk dengan barcode/SKU itu tidak ditemukan");
    });
    var discEl = $("#pos-discount");
    if (discEl) discEl.addEventListener("input", renderCart);

    // Payment modal
    var modal = $("#pay-modal");
    var payForm = $("#pay-form");
    function openPay() {
      if (!Object.keys(cart).length) { alert("Keranjang masih kosong"); return; }
      var t = totals();
      $("#pay-total").textContent = fmt(t.total);
      $("#pay-amount").value = t.total;
      $("#pay-change").textContent = fmt(0);
      modal.classList.add("open");
      $("#pay-amount").focus();
    }
    $("#open-pay").addEventListener("click", openPay);
    $all("[data-close-modal]").forEach(function (b) { b.addEventListener("click", function () { modal.classList.remove("open"); }); });
    var amountEl = $("#pay-amount");
    function updateChange() {
      var t = totals();
      var paid = Math.floor(Number(amountEl.value) || 0);
      var ch = paid - t.total;
      $("#pay-change").textContent = fmt(ch >= 0 ? ch : 0);
      $("#pay-change").style.color = ch < 0 ? "#b42318" : "#1a7f37";
    }
    if (amountEl) amountEl.addEventListener("input", updateChange);
    $all("[data-quick-cash]").forEach(function (b) {
      b.addEventListener("click", function () { amountEl.value = Number(b.getAttribute("data-quick-cash")); updateChange(); });
    });
    if (payForm) payForm.addEventListener("submit", function (e) {
      var t = totals();
      var paid = Math.floor(Number(amountEl.value) || 0);
      if (paid < t.total) { e.preventDefault(); alert("Jumlah bayar kurang dari total"); return; }
      if (!serverOnline) {
        e.preventDefault();
        var items = Object.keys(cart).map(function (k) { return { product_id: Number(k), qty: cart[k].qty }; });
        var csrfInput = payForm.querySelector('input[name="csrf"]');
        var csrfVal = csrfInput ? csrfInput.value : "";
        var custEl = $("#pos-customer");
        var methodEl = $("#pay-method");
        var sale = {
          csrf: csrfVal,
          items: items,
          discount: t.discount,
          customer_id: custEl ? custEl.value : "",
          payment_method: methodEl ? methodEl.value : "cash",
          amount_paid: paid,
          created_at: new Date().toISOString()
        };
        var list = loadPending();
        list.push(sale);
        savePending(list);
        items.forEach(function (it) {
          var p = products.filter(function (x) { return x.id === it.product_id; })[0];
          if (p && typeof p.stock === "number" && p.stock >= 0) p.stock = Math.max(0, p.stock - it.qty);
        });
        cart = {};
        renderCart();
        modal.classList.remove("open");
        alert("Transaksi disimpan offline. Akan disinkron saat online.");
        updatePendingUI();
        return;
      }
      var items2 = Object.keys(cart).map(function (k) { return { product_id: Number(k), qty: cart[k].qty }; });
      $("#pay-items").value = JSON.stringify(items2);
      $("#pay-discount").value = t.discount;
    });

    renderCart();
    ping();
    updatePendingUI();
  }

  // Purchase form item rows
  var purchaseForm = $("#purchase-form");
  if (purchaseForm) {
    var tpl = $("#item-row-tpl");
    var rowsEl = $("#purchase-items");
    function recalcPurchase() {
      var total = 0;
      $all(".item-row", rowsEl).forEach(function (r) {
        var qty = Number($("input[name=qty]", r).value) || 0;
        var price = Number($("input[name=price]", r).value) || 0;
        var sub = qty * price;
        $(".line-total", r).textContent = fmt(sub);
        total += sub;
      });
      $("#purchase-total").textContent = fmt(total);
    }
    function addRow() {
      var idx = $all(".item-row", rowsEl).length;
      var wrap = document.createElement("div");
      wrap.innerHTML = tpl.innerHTML.replace(/__IDX__/g, idx);
      rowsEl.appendChild(wrap.firstElementChild);
      recalcPurchase();
    }
    $("#add-item").addEventListener("click", addRow);
    rowsEl.addEventListener("input", recalcPurchase);
    rowsEl.addEventListener("change", function (e) {
      if (e.target.matches("select[name=product]")) {
        var opt = e.target.selectedOptions[0];
        var row = e.target.closest(".item-row");
        var priceInput = $("input[name=price]", row);
        if (opt && opt.getAttribute("data-price") && (!priceInput.value || priceInput.dataset.auto === "1")) {
          priceInput.value = opt.getAttribute("data-price");
          priceInput.dataset.auto = "1";
        }
        recalcPurchase();
      } else recalcPurchase();
    });
    rowsEl.addEventListener("click", function (e) {
      var btn = e.target.closest("[data-remove-row]");
      if (!btn) return;
      btn.closest(".item-row").remove();
      recalcPurchase();
    });
    if (!$all(".item-row", rowsEl).length) addRow();
    recalcPurchase();
  }
})();
