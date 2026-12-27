**FREE
dcl-s n int(10);
exec sql select a.X into :n from TA a right outer join TB b on a.ID = b.ID;
exec sql select c.X into :n from TC c full join TD d on c.ID = d.ID;
exec sql select e.X into :n from TE e cross join TF f where f.Y = 1;
exec sql select g.X into :n from TG g exception join TH h on g.ID = h.ID;
exec sql select i.X into :n from TI i left join (TJ j join TK k on j.ID = k.ID) on i.ID = j.ID;
*inlr = *on;
