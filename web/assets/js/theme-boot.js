/* theme-boot.js —— 放在 <head> 里，避免主题闪一下 */
(function(){
  try{
    var t = localStorage.getItem('rd-theme');
    if (t) document.documentElement.dataset.theme = t;
  }catch(e){}
})();
