local f=assert(io.open('automods/balatrobot/src/lua/utils/gamestate.lua','r'))
local text=f:read('*a')
f:close()
local first=text:find('local function extract_card_value',1,true)
local visible=assert((loadstring or load)(text:sub(1,first-1)..'\nreturn visible_stats'))()
G={GAME={current_round={mail_card={rank='Ace'},idol_card={rank='10',suit='Hearts'},
     ancient_card={suit='Clubs'},castle_card={suit='Spades'}}, consumeable_usage_total={tarot=13}}}
local function read(key,fields,back)
  local value={}
  fields.set='Joker'
  visible({ability=fields,config={center_key=key},facing=back and "back" or "front"},value)
  return value
end
assert(read('j_flash',{mult=24}).counter==24)
assert(read('j_hologram',{x_mult=2.75}).counter==2.75)
assert(read('j_ice_cream',{extra={chips=55}}).counter==55)
assert(read('j_rocket',{extra={dollars=7}}).counter==7)
assert(read('j_mail',{}).target_rank=='A')
assert(read('j_idol',{}).target_rank=='T' and read('j_idol',{}).target_suit=='H')
assert(read('j_ancient',{}).target_suit=='C')
assert(read('j_castle',{extra={chips=54}}).target_suit=='S')
assert(read('j_fortune_teller',{}).counter==13)
assert(read('j_ride_the_bus',{mult=0}).counter==0)
assert(read('j_campfire',{x_mult=3},true).counter==nil)
assert(read('j_ancient',{},true).target_suit==nil)
local card={}
visible({ability={set='Default',perma_bonus=17},config={}},card)
assert(card.bonus==17)
print("PASS numeric current bonuses, translated-text-independent round targets, hidden Joker exclusions")
