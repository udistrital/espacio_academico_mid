package services

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/astaxie/beego"
	"github.com/astaxie/beego/logs"
	"github.com/udistrital/espacio_academico_mid/helpers"
	"github.com/udistrital/espacio_academico_mid/utils"
	requestmanager "github.com/udistrital/espacio_academico_mid/utils/requestManager"
	"github.com/udistrital/utils_oas/request"
	"github.com/udistrital/utils_oas/requestresponse"
	"golang.org/x/sync/errgroup"
	"golang.org/x/text/unicode/norm"
)

// FUNCIONES PRINCIPALES

func GetAcademicSpacesByProject(idProyecto int64) requestresponse.APIResponse {
	/*
		consulta espacios academicos por proyecto
	*/
	var Espacios_academicos_1 map[string]interface{}
	Espacios_academicos_1Err := request.GetJson(beego.AppConfig.String("EspaciosAcademicosService")+
		fmt.Sprintf("espacio-academico?query=activo:true,proyecto_academico_id:%v,espacio_academico_padre&limit=0", idProyecto), &Espacios_academicos_1)
	if Espacios_academicos_1Err != nil || Espacios_academicos_1["Success"] == false || Espacios_academicos_1["Status"] != "200" {
		if Espacios_academicos_1Err == nil {
			Espacios_academicos_1Err = fmt.Errorf("EspaciosAcademicosService: %v", Espacios_academicos_1["Message"])
		}
		logs.Error(Espacios_academicos_1Err.Error())
		return requestresponse.APIResponseDTO(false, 404, nil, Espacios_academicos_1Err.Error())
	}
	/*
		consulta parametros, clase, enfoque
	*/
	idClase := 51
	var ClaseEspacio map[string]interface{}
	ClaseEspacioErr := request.GetJson("http://"+beego.AppConfig.String("ParametroService")+
		fmt.Sprintf("parametro?query=TipoParametroId:%v&limit=0&fields=Id,Nombre,CodigoAbreviacion", idClase), &ClaseEspacio)
	if ClaseEspacioErr != nil || fmt.Sprintf("%v", ClaseEspacio) == "[map[]]" {
		if ClaseEspacioErr == nil {
			ClaseEspacioErr = fmt.Errorf("ParametroService: query for clases is empty")
		}
		logs.Error(ClaseEspacioErr.Error())
		return requestresponse.APIResponseDTO(false, 404, nil, ClaseEspacioErr.Error())
	}
	clases := ClaseEspacio["Data"].([]interface{})
	idEnfoque := 68
	var EnfoqueEspacio map[string]interface{}
	EnfoqueEspacioErr := request.GetJson("http://"+beego.AppConfig.String("ParametroService")+
		fmt.Sprintf("parametro?query=TipoParametroId:%v&limit=0&fields=Id,CodigoAbreviacion", idEnfoque), &EnfoqueEspacio)
	if EnfoqueEspacioErr != nil || fmt.Sprintf("%v", EnfoqueEspacio) == "[map[]]" {
		if EnfoqueEspacioErr == nil {
			EnfoqueEspacioErr = fmt.Errorf("ParametroService: query for enfoques is empty")
		}
		logs.Error(EnfoqueEspacioErr.Error())
		return requestresponse.APIResponseDTO(false, 404, nil, EnfoqueEspacioErr.Error())
	}
	enfoques := EnfoqueEspacio["Data"].([]interface{})
	/*
		Construcción información requerida
	*/
	var EspaciosAcademicos []interface{}
	wge := new(errgroup.Group)
	var mutex sync.Mutex // Mutex para proteger el acceso a resultados

	wge.SetLimit(-1)
	for _, espacio := range Espacios_academicos_1["Data"].([]interface{}) {
		espacio := espacio
		wge.Go(func() error {
			var nombresEspacios []map[string]interface{}
			var nombresEspaciosStr string = ""
			if reflect.TypeOf(espacio.(map[string]interface{})["espacios_requeridos"]).Kind() == reflect.Slice {
				for _, requerido := range espacio.(map[string]interface{})["espacios_requeridos"].([]interface{}) {
					nombreEspacio, err := getLocalEspacioAcademico(requerido.(string), Espacios_academicos_1["Data"].([]interface{}))
					if err != nil {
						nombreEspacio, err = getLineaEspacioAcademico(requerido.(string))
						if err != nil {
							nombreEspacio = "No encontrado..."
						}
					}
					nombresEspacios = append(nombresEspacios, map[string]interface{}{
						"_id":    requerido.(string),
						"nombre": nombreEspacio,
					})
					nombresEspaciosStr += nombreEspacio + ", "
				}
			}
			nombreClase, err := getClase(espacio.(map[string]interface{})["clasificacion_espacio_id"].(float64), clases)
			if err != nil {
				nombreClase = "No encontrado..."
			}
			formatoEspacio := map[string]interface{}{
				"_id":               espacio.(map[string]interface{})["_id"].(string),
				"nombre":            espacio.(map[string]interface{})["nombre"].(string),
				"prerequisitos":     nombresEspacios,
				"prerequisitos_str": nombresEspaciosStr,
				"clase":             nombreClase,
				"creditos":          espacio.(map[string]interface{})["creditos"].(float64),
				"htd":               espacio.(map[string]interface{})["distribucion_horas"].(map[string]interface{})["HTD"].(float64),
				"htc":               espacio.(map[string]interface{})["distribucion_horas"].(map[string]interface{})["HTC"].(float64),
				"hta":               espacio.(map[string]interface{})["distribucion_horas"].(map[string]interface{})["HTA"].(float64),
			}
			for _, clase := range clases {
				code := clase.(map[string]interface{})["CodigoAbreviacion"].(string)
				value := 0
				if clase.(map[string]interface{})["Id"].(float64) == espacio.(map[string]interface{})["clasificacion_espacio_id"].(float64) {
					value = 1
				}
				formatoEspacio[code] = value
			}
			for _, enfoque := range enfoques {
				code := enfoque.(map[string]interface{})["CodigoAbreviacion"].(string)
				code = strings.Replace(code, "-", "_", -1)
				value := 0
				if enfoque.(map[string]interface{})["Id"].(float64) == espacio.(map[string]interface{})["enfoque_id"].(float64) {
					value = 1
				}
				formatoEspacio[code] = value
			}

			mutex.Lock()
			EspaciosAcademicos = append(EspaciosAcademicos, formatoEspacio)
			mutex.Unlock()

			return nil
		})
	}
	//Si existe error, se realiza
	if err := wge.Wait(); err != nil {
		return requestresponse.APIResponseDTO(false, 400, nil, err)
	}
	/*
		entrega de respuesta existosa :)
	*/
	return requestresponse.APIResponseDTO(true, 200, EspaciosAcademicos)
}

func PutAcademicSpaceAssignPeriod(data []byte) requestresponse.APIResponse {
	var periodRequestBody map[string]interface{}
	var response []map[string]interface{}

	if err := json.Unmarshal(data, &periodRequestBody); err == nil {
		parentId := fmt.Sprintf("%v", periodRequestBody["padre"])
		queryParams := "query=activo:true,espacio_academico_padre:" +
			parentId + "&fields=_id,grupo,periodo_id"
		groups := utils.Slice2SliceString(periodRequestBody["grupo"].([]interface{}))
		periodIdReq := int(periodRequestBody["periodo_id"].(float64))

		if resSpaces, errSpace := utils.GetAcademicSpacesByQuery(queryParams); errSpace == nil {
			if resSpaces != nil {
				spaces := resSpaces.([]any)
				if assignedSpaces, errAssign := assignExistingPeriod(spaces, &groups, periodIdReq); errAssign == nil {
					response = append(response, assignedSpaces...)
					if len(groups) > 0 {
						if newSpaces, errNewSpaces := createAcademicSpaceChild(parentId, groups, periodIdReq); errNewSpaces == nil {
							response = append(response, newSpaces...)
							return requestresponse.APIResponseDTO(true, 200, response)
						} else {
							if newSpaces != nil {
								response = append(response, newSpaces...)
							}
							return requestresponse.APIResponseDTO(false, 400, response, "No fue posible asignar todos los espacios académicos")
						}
					} else {
						return requestresponse.APIResponseDTO(true, 200, response)
					}
				} else {
					if assignedSpaces != nil {
						return requestresponse.APIResponseDTO(false, 400, assignedSpaces, "No fue posible asignar todos los espacios académicos")
					} else {
						return requestresponse.APIResponseDTO(false, 400, nil, "Espacios académicos no encontrados")
					}
				}
			} else {
				return requestresponse.APIResponseDTO(false, 400, nil, "Espacios académicos no encontrados")
			}
		} else {
			if newSpaces, errNewSpaces := createAcademicSpaceChild(parentId, groups, periodIdReq); errNewSpaces == nil {
				response = append(response, newSpaces...)
				return requestresponse.APIResponseDTO(true, 200, response)
			} else {
				if newSpaces != nil {
					response = append(response, newSpaces...)
				}
				return requestresponse.APIResponseDTO(false, 400, response, "No fue posible asignar todos los espacios académicos")
			}
		}
	} else {
		errResponse, statusCode := requestmanager.MidResponseFormat(
			"AsignarPeriodoEspacioAcadémico", "PUT", false, err.Error())
		return requestresponse.APIResponseDTO(false, statusCode, errResponse, err.Error())
	}
}

// FUNCIONES AXILIARES

func getLocalEspacioAcademico(_id string, espacios []interface{}) (string, error) {
	for _, espacio := range espacios {
		if _id == espacio.(map[string]interface{})["_id"] {
			return espacio.(map[string]interface{})["nombre"].(string), nil
		}
	}
	return "", fmt.Errorf("not found")
}

func getLineaEspacioAcademico(_id string) (string, error) {
	var nombreEspacio map[string]interface{}
	nombreEspacioErr := request.GetJson(beego.AppConfig.String("EspaciosAcademicosService")+
		fmt.Sprintf("espacio-academico/%v", _id), &nombreEspacio)
	if nombreEspacioErr != nil || nombreEspacio["Success"] == false || nombreEspacio["Status"] != "200" {
		if nombreEspacioErr == nil {
			nombreEspacioErr = fmt.Errorf("EspaciosAcademicosService: %v", nombreEspacio["Message"])
		}
		return "", nombreEspacioErr
	}
	return nombreEspacio["Data"].(map[string]interface{})["nombre"].(string), nil
}

func getClase(id float64, clases []interface{}) (string, error) {
	for _, clase := range clases {
		if id == clase.(map[string]interface{})["Id"].(float64) {
			return clase.(map[string]interface{})["Nombre"].(string), nil
		}
	}
	return "", fmt.Errorf("not found")
}

func contarYSepararGrupos(cadena string) (int, []string) {
	// Dividir la cadena en Grupos utilizando la coma como separador
	grupos := strings.Split(cadena, ",")

	// Eliminar espacios en blanco alrededor de cada Grupos
	for i := 0; i < len(grupos); i++ {
		grupos[i] = strings.TrimSpace(grupos[i])
	}

	// Devolver la cantidad de Grupos y el slice de Grupos
	return len(grupos), grupos
}

func assignExistingPeriod(academicSpaces []interface{}, groups *[]string, periodIdReq int) ([]map[string]interface{}, error) {
	var result []map[string]interface{}
	spaceBody := map[string]interface{}{"periodo_id": periodIdReq}

	for _, space := range academicSpaces {
		spaceMap := space.(map[string]interface{})

		// unassigned period
		periodId := spaceMap["periodo_id"]
		if periodId == nil {
			validSpace, errValidation := validateGroup(groups, fmt.Sprintf("%v", spaceMap["grupo"]))
			if validSpace {
				// partial update
				if responseSpace, errSpace := utils.UpdateAcademicSpace(fmt.Sprintf("%v", spaceMap["_id"]), spaceBody); errSpace == nil {
					result = append(result, responseSpace)
				} else {
					return result, errValidation
				}
			} else if errValidation != nil {
				return result, errValidation
			}
		} else if reflect.TypeOf(periodId).Kind() == reflect.Int || reflect.TypeOf(periodId).Kind() == reflect.Float64 {
			if int(periodId.(float64)) == 0 {
				validSpace, errValidation := validateGroup(groups, fmt.Sprintf("%v", spaceMap["grupo"]))
				if validSpace {
					// partial update
					if responseSpace, errSpace := utils.UpdateAcademicSpace(fmt.Sprintf("%v", spaceMap["_id"]), spaceBody); errSpace != nil {
						result = append(result, responseSpace)
					} else {
						return result, errValidation
					}
				} else if errValidation != nil {
					return result, errValidation
				}
			}
		} else if reflect.TypeOf(periodId).Kind() == reflect.String {
			validSpace, errValidation := validateGroup(groups, fmt.Sprintf("%v", spaceMap["grupo"]))
			if validSpace {
				// partial update
				if responseSpace, errSpace := utils.UpdateAcademicSpace(fmt.Sprintf("%v", spaceMap["_id"]), spaceBody); errSpace != nil {
					result = append(result, responseSpace)
				} else {
					return result, errValidation
				}
			} else if errValidation != nil {
				return result, errValidation
			}
		}

		if len(*groups) == 0 {
			return result, nil
		}
	}
	return result, nil
}

func createAcademicSpaceChild(parent string, groups []string, periodIdReq int) ([]map[string]interface{}, error) {
	var newSpace map[string]interface{}
	var result []map[string]interface{}
	queryParams := "query=_id:" + fmt.Sprintf("%v", parent)
	urlAcademicSpaces := beego.AppConfig.String("EspaciosAcademicosService") + "espacio-academico"

	if resSpaces, errSpace := utils.GetAcademicSpacesByQuery(queryParams); errSpace == nil {
		if space := resSpaces.([]any); space != nil {
			spaceBody := space[0].(map[string]any)
			spaceBody["espacio_academico_padre"] = spaceBody["_id"]
			delete(spaceBody, "_id")
			delete(spaceBody, "fecha_creacion")
			delete(spaceBody, "fecha_modificacion")

			for _, group := range groups {
				spaceBody["grupo"] = group
				spaceBody["periodo_id"] = periodIdReq
				if errNewSpace := helpers.SendJson(urlAcademicSpaces, "POST", &newSpace, spaceBody); errNewSpace == nil {
					result = append(result, newSpace["Data"].(map[string]interface{}))
				} else {
					return result, fmt.Errorf("EspaciosAcademicosService Error creando espacios académicos")
				}
			}
			return result, nil
		} else {
			return nil, fmt.Errorf("espacio académico padre no encontrado")
		}
	} else {
		return nil, errSpace
	}
}

func validateGroup(groups *[]string, group string) (bool, error) {
	var errRemove error
	contains, idx := utils.ContainsStringIndex(*groups, group)
	if contains {
		*groups, errRemove = utils.RemoveIndexString(*groups, idx)
		if errRemove == nil {
			return true, nil
		} else {
			return false, errRemove
		}
	}
	return false, nil
}

func GetEspacioAcademico(espacioAcademicoId string) requestresponse.APIResponse {
	urlEspacioAcademico := beego.AppConfig.String("EspaciosAcademicosService") + "espacio-academico/" + espacioAcademicoId
	var espacioAcademico map[string]interface{}
	if err := request.GetJson(urlEspacioAcademico, &espacioAcademico); err != nil {
		return requestresponse.APIResponseDTO(false, 500, "Error en el servicio de espacio academico"+err.Error(), nil)
	}
	espacioAcademico = espacioAcademico["Data"].(map[string]interface{})

	proyectoId := fmt.Sprintf("%v", espacioAcademico["proyecto_academico_id"])

	proyecto, err := helpers.GetPoyectoAcademico(proyectoId)
	if err != nil {
		return requestresponse.APIResponseDTO(false, 500, nil, err.Error())
	}

	espacioAcademico["proyecto_academico"] = proyecto["Nombre"]

	return requestresponse.APIResponseDTO(true, 200, espacioAcademico, "")
}

func GetGruposDeEspacioAcademicoPorPeriodo(espacioAcademicoId, periodoId string) requestresponse.APIResponse {
	urlGrupos := beego.AppConfig.String("EspaciosAcademicosService") +
		"espacio-academico?query=activo:true,espacio_academico_padre:" + espacioAcademicoId + ",periodo_id:" + periodoId + "&limit=0"
	var resGrupos map[string]interface{}
	if err := request.GetJson(urlGrupos, &resGrupos); err != nil {
		return requestresponse.APIResponseDTO(false, 500, "Error en el servicio de espacio academico"+err.Error(), nil)
	}
	gruposDeEspacio := resGrupos["Data"].([]interface{})

	for _, grupo := range gruposDeEspacio {
		grupoMap := grupo.(map[string]interface{})
		docenteId := fmt.Sprintf("%v", grupoMap["docente_id"])

		if docenteId == "0" {
			grupoMap["docente"] = nil
		} else {
			docente, err := helpers.GetDocente(docenteId)
			if err != nil {
				return requestresponse.APIResponseDTO(false, 500, nil, err.Error())
			}
			grupoMap["docente"] = helpers.CapitalizeWords(docente["NombreCompleto"].(string))
		}
	}

	return requestresponse.APIResponseDTO(true, 200, gruposDeEspacio, "")
}

func DeleteGrupoEspacioAcademico(grupoId string) requestresponse.APIResponse {
	urlColocaciones := beego.AppConfig.String("HorarioService") +
		"colocacion-espacio-academico?query=Activo:true,EspacioAcademicoId:" + grupoId
	var resColocaciones map[string]interface{}
	if err := request.GetJson(urlColocaciones, &resColocaciones); err != nil {
		return requestresponse.APIResponseDTO(false, 500, "Error en el servicio de espacio academico"+err.Error(), nil)
	}

	if len(resColocaciones["Data"].([]interface{})) > 0 {
		return requestresponse.APIResponseDTO(true, 200, nil, "Grupo con colocaciones")
	}

	_, err := helpers.DesactivarGrupoEspacioAcademico(grupoId)
	if err != nil {
		return requestresponse.APIResponseDTO(false, 500, nil, err.Error())
	}

	return requestresponse.APIResponseDTO(true, 200, nil, "delete success")
}

func ActivarGrupoEspacioAcademico(grupoId string) requestresponse.APIResponse {
	urlGrupo := beego.AppConfig.String("EspaciosAcademicosService") + "espacio-academico?query=_id:" + grupoId
	fmt.Println(urlGrupo)
	var grupo map[string]interface{}
	if err := request.GetJson(urlGrupo, &grupo); err != nil {
		return requestresponse.APIResponseDTO(false, 500, "Error en el servicio de espacio academico"+err.Error(), nil)
	}

	grupoData := grupo["Data"].([]interface{})[0].(map[string]interface{})
	grupoData["activo"] = true

	urlGrupoPut := beego.AppConfig.String("EspaciosAcademicosService") + "espacio-academico/" + grupoId
	var grupoPut map[string]interface{}
	if err := request.SendJson(urlGrupoPut, "PUT", &grupoPut, grupoData); err != nil {
		return requestresponse.APIResponseDTO(false, 500, "Error en el servicio de espacio academico"+err.Error(), nil)
	}

	return requestresponse.APIResponseDTO(true, 200, grupoPut["Data"], "")
}

func PostEspacioAcademico(data []byte) requestresponse.APIResponse {
	var spaceBody map[string]interface{}
	if err := json.Unmarshal(data, &spaceBody); err != nil {
		return requestresponse.APIResponseDTO(false, 400, nil, "El body no contiene JSON válido")
	}

	name, ok := spaceBody["nombre"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return requestresponse.APIResponseDTO(false, 400, nil, "El campo nombre es obligatorio")
	}
	planIDValue, exists := spaceBody["plan_estudio_id"]
	planID := fmt.Sprint(planIDValue)
	if !exists || planIDValue == nil || planID == "" || planID == "<nil>" {
		return requestresponse.APIResponseDTO(false, 400, nil, "El campo plan_estudio_id es obligatorio")
	}

	planQuery := "query=" + url.QueryEscape("plan_estudio_id:"+planID) +
		"&fields=prefijo_plan,consecutivo,codigo_abreviacion&limit=0"
	planSpaces, err := getAcademicSpaceRecords(planQuery)
	if err != nil {
		logs.Error("Error consultando espacios del plan de estudio: %v", err)
		return requestresponse.APIResponseDTO(false, 502, nil, "No fue posible consultar los espacios del plan de estudio")
	}

	prefix := findPlanPrefix(planSpaces)
	if prefix == "" {
		allPrefixes, err := getAcademicSpaceRecords("fields=prefijo_plan&limit=0")
		if err != nil {
			logs.Error("Error consultando prefijos de planes de estudio: %v", err)
			return requestresponse.APIResponseDTO(false, 502, nil, "No fue posible generar el prefijo del plan de estudio")
		}
		prefix = nextPlanPrefix(allPrefixes)
	}

	consecutive := nextConsecutive(planSpaces)
	abbreviation, err := generateAbbreviation(name, consecutive, existingAbbreviations(planSpaces))
	if err != nil {
		return requestresponse.APIResponseDTO(false, 400, nil, err.Error())
	}
	spaceBody["codigo"] = fmt.Sprintf("%s%04d", prefix, consecutive)
	spaceBody["codigo_abreviacion"] = abbreviation
	spaceBody["prefijo_plan"] = prefix
	spaceBody["consecutivo"] = consecutive

	urlAcademicSpaces := beego.AppConfig.String("EspaciosAcademicosService") + "espacio-academico"
	var response map[string]interface{}
	if err := helpers.SendJson(urlAcademicSpaces, "POST", &response, spaceBody); err != nil {
		logs.Error("Error enviando espacio académico al CRUD: %v", err)
		return requestresponse.APIResponseDTO(false, 502, nil, "Error al crear el espacio académico en el CRUD")
	}
	if response == nil {
		return requestresponse.APIResponseDTO(false, 502, nil, "El CRUD devolvió una respuesta vacía")
	}
	if success, ok := response["Success"].(bool); !ok || !success {
		status := responseStatus(response["Status"], 400)
		if status < 400 {
			status = 400
		}
		message := fmt.Sprintf("%v", response["Message"])
		logs.Error("El CRUD rechazó la creación del espacio académico: %s", message)
		return requestresponse.APIResponseDTO(false, status, response["Data"], message)
	}

	status := responseStatus(response["Status"], 201)
	return requestresponse.APIResponseDTO(true, status, response["Data"], response["Message"])
}

func getAcademicSpaceRecords(query string) ([]map[string]interface{}, error) {
	response, err := utils.GetAcademicSpacesByQuery(query)
	if err != nil {
		return nil, err
	}
	spaces, ok := response.([]interface{})
	if !ok {
		return nil, fmt.Errorf("respuesta inválida del CRUD de espacios académicos")
	}
	records := make([]map[string]interface{}, 0, len(spaces))
	for _, space := range spaces {
		record, ok := space.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("registro de espacio académico inválido")
		}
		records = append(records, record)
	}
	return records, nil
}

func responseStatus(value interface{}, fallback int) int {
	status, err := strconv.Atoi(fmt.Sprint(value))
	if err != nil || status < 100 || status > 599 {
		return fallback
	}
	return status
}

func findPlanPrefix(spaces []map[string]interface{}) string {
	for _, space := range spaces {
		if prefix, ok := space["prefijo_plan"].(string); ok && prefix != "" {
			return prefix
		}
	}
	return ""
}

func nextConsecutive(spaces []map[string]interface{}) int {
	maximum := 0
	for _, space := range spaces {
		var consecutive int
		switch value := space["consecutivo"].(type) {
		case float64:
			consecutive = int(value)
		case int:
			consecutive = value
		case string:
			consecutive, _ = strconv.Atoi(value)
		}
		if consecutive > maximum {
			maximum = consecutive
		}
	}
	return maximum + 1
}

func existingAbbreviations(spaces []map[string]interface{}) []string {
	abbreviations := make([]string, 0, len(spaces))
	for _, space := range spaces {
		if abbreviation, ok := space["codigo_abreviacion"].(string); ok {
			abbreviations = append(abbreviations, abbreviation)
		}
	}
	return abbreviations
}

func nextPlanPrefix(spaces []map[string]interface{}) string {
	maximum := 0
	width := 3
	for _, space := range spaces {
		prefix, ok := space["prefijo_plan"].(string)
		if !ok || !isDigits(prefix) {
			continue
		}
		value, err := strconv.Atoi(prefix)
		if err != nil {
			continue
		}
		if value > maximum {
			maximum = value
		}
		if len(prefix) > width {
			width = len(prefix)
		}
	}
	return fmt.Sprintf("%0*d", width, maximum+1)
}

var abbreviationStopWords = map[string]struct{}{
	"DE": {}, "DEL": {}, "LA": {}, "LAS": {}, "EL": {}, "LOS": {},
	"Y": {}, "E": {}, "EN": {}, "A": {}, "PARA": {}, "CON": {}, "POR": {},
}

var romanNumberPattern = regexp.MustCompile(`^(M{0,3})(CM|CD|D?C{0,3})(XC|XL|L?X{0,3})(IX|IV|V?I{0,3})$`)

func generateAbbreviation(name string, consecutive int, existing []string) (string, error) {
	words := normalizeName(name)
	if len(words) == 0 {
		return "", fmt.Errorf("el nombre debe contener al menos una palabra útil para generar la abreviación")
	}
	suffix := consecutive
	explicitLevel := false
	last := words[len(words)-1]
	if isDigits(last) {
		if number, err := strconv.ParseInt(last, 10, 64); err == nil && number <= 9007199254740991 {
			suffix = int(number)
			explicitLevel = true
			words = words[:len(words)-1]
		}
	} else if number, ok := romanToNumber(last); ok {
		suffix = number
		explicitLevel = true
		words = words[:len(words)-1]
	}

	usefulWords := make([]string, 0, len(words))
	for _, word := range words {
		if _, stopWord := abbreviationStopWords[word]; !stopWord {
			usefulWords = append(usefulWords, word)
		}
	}

	var root string
	switch len(usefulWords) {
	case 0:
		return "", fmt.Errorf("el nombre debe contener al menos una palabra útil para generar la abreviación")
	case 1:
		length := 6
		if explicitLevel {
			length = 4
		}
		root = truncateWord(usefulWords[0], length)
	case 2:
		root = truncateWord(usefulWords[0], 4) + truncateWord(usefulWords[1], 3)
	default:
		root = truncateWord(usefulWords[0], 3) +
			truncateWord(usefulWords[1], 2) +
			truncateWord(usefulWords[2], 2)
	}

	for abbreviationHasLevel(root, suffix, existing) {
		suffix++
	}
	return fmt.Sprintf("%s%d", root, suffix), nil
}

func normalizeName(name string) []string {
	normalized := strings.ToUpper(norm.NFD.String(name))
	var builder strings.Builder
	for _, character := range normalized {
		switch {
		case unicode.Is(unicode.Mn, character):
			continue
		case character >= 'A' && character <= 'Z':
			builder.WriteRune(character)
		case character >= '0' && character <= '9':
			builder.WriteRune(character)
		default:
			builder.WriteByte(' ')
		}
	}
	return strings.Fields(builder.String())
}

func abbreviationHasLevel(root string, level int, existing []string) bool {
	for _, abbreviation := range existing {
		normalized := strings.ToUpper(strings.TrimSpace(abbreviation))
		if !strings.HasPrefix(normalized, root) {
			continue
		}
		suffix := normalized[len(root):]
		if isDigits(suffix) {
			number, err := strconv.Atoi(suffix)
			if err == nil && number == level {
				return true
			}
		} else if number, ok := romanToNumber(suffix); ok && number == level {
			return true
		}
	}
	return false
}

func romanToNumber(roman string) (int, bool) {
	if roman == "" || !romanNumberPattern.MatchString(roman) {
		return 0, false
	}
	values := map[rune]int{
		'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000,
	}
	total := 0
	for index, character := range roman {
		value := values[character]
		nextValue := 0
		if index+1 < len(roman) {
			nextValue = values[rune(roman[index+1])]
		}
		if value < nextValue {
			total -= value
		} else {
			total += value
		}
	}
	return total, true
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func truncateWord(word string, length int) string {
	if len(word) > length {
		return word[:length]
	}
	return word
}
